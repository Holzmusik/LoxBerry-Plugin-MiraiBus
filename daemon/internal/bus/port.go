// Package bus: ein Port-Worker pro serieller Schnittstelle. Der Worker ist
// der EINZIGE, der das Device oeffnet ("ein Port, ein Besitzer") - zyklische
// Abfragen, MQTT-Schreibbefehle, Diagnose-Lesen/-Schreiben und der Bus-Scan
// laufen alle ueber seine Anfrage-Queue und damit strikt nacheinander. Zwei
// Prozesse am selben RS485-Bus wuerden sich die Antworten gegenseitig
// wegschnappen.
package bus

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/simonvetter/modbus"

	"miraibus/internal/config"
	"miraibus/internal/regs"
)

// Sink empfaengt Werte/Zustaende zum Publizieren (implementiert von
// internal/bridge). Wird aus den Port-Goroutinen aufgerufen.
type Sink interface {
	PublishValues(deviceID string, values map[string]string)
	PublishDeviceOnline(deviceID string, online bool, lastPoll time.Time)
	PublishPortState(portID, state string)
}

// offlineAfter: so viele komplett fehlgeschlagene Abfragezyklen in Folge,
// bis ein Geraet als offline gilt (einzelne Aussetzer auf dem Bus sind
// normal und sollen in Loxone keinen Alarm ausloesen).
const offlineAfter = 3

type device struct {
	cfg    config.DeviceConfig
	blocks []regs.Block
	byName map[string]int
	next   time.Time
	fails  int
	online bool
	known  bool // online-Zustand schon einmal publiziert
}

type ReadRequest struct {
	Slave   int    `json:"slave"`
	Table   string `json:"table"`
	Address int    `json:"address"`
	Count   int    `json:"count"`
}

type ReadResult struct {
	Registers []uint16 `json:"registers,omitempty"`
	Bits      []bool   `json:"bits,omitempty"`
	RawHex    string   `json:"raw_hex,omitempty"`
}

type WriteRequest struct {
	Slave   int      `json:"slave"`
	Table   string   `json:"table"`
	Address int      `json:"address"`
	Values  []uint16 `json:"values"`
	Bits    []bool   `json:"bits"`
}

type ScanRequest struct {
	From    int    `json:"from"`
	To      int    `json:"to"`
	Table   string `json:"table"`
	Address int    `json:"address"`
	Count   int    `json:"count"`
}

type setRequest struct {
	device, register, payload string
}

type request struct {
	read  *ReadRequest
	write *WriteRequest
	scan  *ScanRequest
	set   *setRequest
	resp  chan result // gepuffert (1), bei set nil
}

type result struct {
	read *ReadResult
	err  error
}

type scanJob struct {
	req     ScanRequest
	table   regs.Table
	current int
}

type Port struct {
	cfg    config.PortConfig
	devs   []*device
	byID   map[string]*device
	reqs   chan *request
	reg    *Registry
	sink   Sink
	client *modbus.ModbusClient
	scan   *scanJob
	state  string
}

// NewPort legt den Worker an; Geraete anderer Ports werden ignoriert.
func NewPort(cfg config.PortConfig, devices []config.DeviceConfig, reg *Registry, sink Sink) *Port {
	p := &Port{
		cfg:  cfg,
		byID: map[string]*device{},
		reqs: make(chan *request, 32),
		reg:  reg,
		sink: sink,
	}
	now := time.Now()
	for i, dc := range devices {
		if dc.Port != cfg.ID || !dc.Enabled {
			continue
		}
		d := &device{cfg: dc, byName: map[string]int{}}
		specs := make([]regs.Spec, len(dc.Registers))
		for j, r := range dc.Registers {
			n, _ := regs.Words(r.Type)
			specs[j] = regs.Spec{Table: regs.Table(r.Table), Address: r.Address, Words: n}
			d.byName[r.Name] = j
		}
		d.blocks = regs.Plan(specs, dc.MaxGap, dc.MaxBlock)
		// Erste Abfragen leicht versetzt, damit nicht alle Geraete im selben
		// Moment faellig sind.
		d.next = now.Add(time.Duration(i) * 200 * time.Millisecond)
		p.devs = append(p.devs, d)
		p.byID[dc.ID] = d
		reg.updateDevice(dc.ID, func(s *DeviceStatus) {
			s.Name, s.Port, s.Slave = dc.Name, dc.Port, dc.SlaveID
			for _, r := range dc.Registers {
				s.Values[r.Name] = ValueStatus{Unit: r.Unit}
			}
		})
		log.Printf("bus %s: Geraet %s (Adresse %d) - %d Werte in %d Anfrage(n) je Zyklus, alle %ds",
			cfg.ID, dc.ID, dc.SlaveID, len(dc.Registers), len(d.blocks), dc.PollIntervalSeconds)
	}
	reg.updatePort(cfg.ID, func(s *PortStatus) {
		s.Label, s.Device, s.State, s.Since = cfg.Label, cfg.Device, "opening", now.Unix()
	})
	return p
}

func (p *Port) ID() string { return p.cfg.ID }

// HasDevice: gehoert das Geraet zu diesem Port?
func (p *Port) HasDevice(id string) bool { _, ok := p.byID[id]; return ok }

// ── Oeffentliche Anfragen (aus API/MQTT-Goroutinen) ────────────────────────

func (p *Port) do(ctx context.Context, r *request) result {
	r.resp = make(chan result, 1)
	select {
	case p.reqs <- r:
	case <-ctx.Done():
		return result{err: fmt.Errorf("Port %s ausgelastet", p.cfg.ID)}
	}
	select {
	case res := <-r.resp:
		return res
	case <-ctx.Done():
		return result{err: fmt.Errorf("Zeitueberschreitung - Port %s antwortet nicht rechtzeitig", p.cfg.ID)}
	}
}

func (p *Port) Read(ctx context.Context, rq ReadRequest) (*ReadResult, error) {
	res := p.do(ctx, &request{read: &rq})
	return res.read, res.err
}

func (p *Port) Write(ctx context.Context, rq WriteRequest) error {
	return p.do(ctx, &request{write: &rq}).err
}

func (p *Port) StartScan(ctx context.Context, rq ScanRequest) error {
	return p.do(ctx, &request{scan: &rq}).err
}

// Set stellt einen MQTT-Schreibbefehl in die Queue, ohne zu warten (wird
// aus dem paho-Callback aufgerufen, der nie blockieren darf).
func (p *Port) Set(deviceID, register, payload string) error {
	select {
	case p.reqs <- &request{set: &setRequest{deviceID, register, payload}}:
		return nil
	default:
		return fmt.Errorf("Warteschlange von Port %s voll", p.cfg.ID)
	}
}

// ── Worker ─────────────────────────────────────────────────────────────────

func (p *Port) Run(ctx context.Context) {
	defer p.closeClient()
	for ctx.Err() == nil {
		if p.client == nil {
			if err := p.open(); err != nil {
				p.setState("error", err.Error())
				if !p.waitRejecting(ctx, 5*time.Second, err) {
					return
				}
				continue
			}
			p.setState("ok", "")
		}
		timer := time.NewTimer(p.nextWait(time.Now()))
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case r := <-p.reqs:
			timer.Stop()
			p.handle(r)
		case <-timer.C:
			p.tick()
		}
	}
}

// waitRejecting wartet bis zum naechsten Oeffnungsversuch und beantwortet
// solange alle Anfragen mit dem Oeffnungsfehler. false = ctx beendet.
func (p *Port) waitRejecting(ctx context.Context, d time.Duration, cause error) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return false
		case <-t.C:
			return true
		case r := <-p.reqs:
			if r.resp != nil {
				r.resp <- result{err: fmt.Errorf("Port %s (%s) nicht geoeffnet: %v", p.cfg.ID, p.cfg.Device, cause)}
			}
		}
	}
}

func (p *Port) open() error {
	parity := modbus.PARITY_NONE
	switch p.cfg.Parity {
	case "E":
		parity = modbus.PARITY_EVEN
	case "O":
		parity = modbus.PARITY_ODD
	}
	// config.Load laesst nur /dev/...-Pfade zu; eine vollstaendige URL
	// (tcp://...) kommt nur aus den Unit-Tests (Modbus-TCP-Testserver).
	url := p.cfg.Device
	if !strings.Contains(url, "://") {
		url = "rtu://" + url
	}
	c, err := modbus.NewClient(&modbus.ClientConfiguration{
		URL:      url,
		Speed:    uint(p.cfg.Baud),
		DataBits: uint(p.cfg.DataBits),
		Parity:   parity,
		StopBits: uint(p.cfg.StopBits),
		Timeout:  time.Duration(p.cfg.TimeoutMs) * time.Millisecond,
	})
	if err != nil {
		return err
	}
	if err := c.Open(); err != nil {
		return err
	}
	p.client = c
	log.Printf("bus %s: %s geoeffnet (%d Baud, %d%s%d, Timeout %dms)", p.cfg.ID, p.cfg.Device,
		p.cfg.Baud, p.cfg.DataBits, p.cfg.Parity, p.cfg.StopBits, p.cfg.TimeoutMs)
	return nil
}

func (p *Port) closeClient() {
	if p.client != nil {
		p.client.Close()
		p.client = nil
	}
}

func (p *Port) setState(state, msg string) {
	if state != p.state {
		if msg != "" {
			log.Printf("bus %s: %s (%s)", p.cfg.ID, state, msg)
		} else {
			log.Printf("bus %s: %s", p.cfg.ID, state)
		}
		p.state = state
		p.sink.PublishPortState(p.cfg.ID, state)
	}
	p.reg.updatePort(p.cfg.ID, func(s *PortStatus) {
		if s.State != state {
			s.Since = time.Now().Unix()
		}
		s.State, s.Error = state, msg
	})
}

func (p *Port) nextWait(now time.Time) time.Duration {
	if p.scan != nil {
		return 0
	}
	wait := time.Hour
	for _, d := range p.devs {
		if w := d.next.Sub(now); w < wait {
			wait = w
		}
	}
	if wait < 0 {
		wait = 0
	}
	return wait
}

func (p *Port) tick() {
	now := time.Now()
	polled := false
	for _, d := range p.devs {
		if p.client == nil {
			return
		}
		if !d.next.After(now) {
			p.pollDevice(d)
			polled = true
			interval := time.Duration(d.cfg.PollIntervalSeconds) * time.Second
			d.next = d.next.Add(interval)
			if !d.next.After(time.Now()) { // im Rueckstand (Bus zu langsam fuer die Intervalle)
				d.next = time.Now().Add(interval)
			}
		}
	}
	if !polled && p.scan != nil && p.client != nil {
		p.scanStep()
	}
}

// isTransportError: Fehler der Schnittstelle selbst (USB-Adapter gezogen,
// Device weg) statt einer Modbus-Antwort/Zeitueberschreitung - dann wird das
// Device geschlossen und neu geoeffnet.
func isTransportError(err error) bool {
	var me modbus.Error
	return err != nil && !errors.As(err, &me)
}

// exceptionNote: ein Geraet, das mit einer Modbus-Exception antwortet, ist
// vorhanden (nur die Anfrage passt nicht) - wichtig fuer den Scan.
func exceptionNote(err error) (string, bool) {
	switch {
	case errors.Is(err, modbus.ErrIllegalDataAddress):
		return "antwortet: Adresse nicht vorhanden", true
	case errors.Is(err, modbus.ErrIllegalFunction):
		return "antwortet: Funktion nicht unterstuetzt", true
	case errors.Is(err, modbus.ErrIllegalDataValue):
		return "antwortet: ungueltige Anzahl", true
	case errors.Is(err, modbus.ErrServerDeviceFailure):
		return "antwortet: Geraetefehler", true
	case errors.Is(err, modbus.ErrServerDeviceBusy), errors.Is(err, modbus.ErrAcknowledge):
		return "antwortet: beschaeftigt", true
	case errors.Is(err, modbus.ErrBadCRC):
		return "Antwort mit CRC-Fehler - Baudrate/Paritaet/Verkabelung pruefen", true
	}
	return "", false
}

// afterRequest zaehlt, haelt die Pause zwischen zwei Anfragen ein und
// schliesst das Device bei Transportfehlern.
func (p *Port) afterRequest(err error) {
	p.reg.updatePort(p.cfg.ID, func(s *PortStatus) {
		s.Requests++
		if err != nil {
			s.Errors++
		}
	})
	if isTransportError(err) {
		log.Printf("bus %s: Schnittstellenfehler, wird neu geoeffnet: %v", p.cfg.ID, err)
		p.closeClient()
		p.setState("error", err.Error())
		return
	}
	if p.cfg.DelayMs > 0 {
		time.Sleep(time.Duration(p.cfg.DelayMs) * time.Millisecond)
	}
}

type blockData struct {
	raw  []byte
	bits []bool
}

func (p *Port) readBlock(slave int, t regs.Table, start, count int) (blockData, error) {
	if p.client == nil {
		return blockData{}, fmt.Errorf("Port nicht geoeffnet")
	}
	if err := p.client.SetUnitId(uint8(slave)); err != nil {
		return blockData{}, err
	}
	var bd blockData
	var err error
	// ACHTUNG: ReadRawBytes erwartet die Anzahl in BYTES, nicht in
	// Registern (simonvetter/modbus client.go readBytes: regCount =
	// quantity/2) - per Integrationstest gefunden.
	switch t {
	case regs.Holding:
		bd.raw, err = p.client.ReadRawBytes(uint16(start), uint16(2*count), modbus.HOLDING_REGISTER)
	case regs.Input:
		bd.raw, err = p.client.ReadRawBytes(uint16(start), uint16(2*count), modbus.INPUT_REGISTER)
	case regs.Coil:
		bd.bits, err = p.client.ReadCoils(uint16(start), uint16(count))
	case regs.Discrete:
		bd.bits, err = p.client.ReadDiscreteInputs(uint16(start), uint16(count))
	default:
		err = fmt.Errorf("Registertyp %q unbekannt", t)
	}
	p.afterRequest(err)
	if err == nil && ((t.IsBit() && len(bd.bits) < count) || (!t.IsBit() && len(bd.raw) < 2*count)) {
		err = fmt.Errorf("Antwort zu kurz")
	}
	return bd, err
}

func (p *Port) pollDevice(d *device) {
	values := map[string]string{}
	anyOK := false
	var lastErr error
	now := time.Now()
	type upd struct {
		name string
		v    ValueStatus
	}
	var updates []upd
	for _, b := range d.blocks {
		bd, err := p.readBlock(d.cfg.SlaveID, b.Table, b.Start, b.Count)
		if err != nil {
			lastErr = fmt.Errorf("%s %d..%d: %w", b.Table, b.Start, b.Start+b.Count-1, err)
			if p.client == nil {
				break
			}
			continue
		}
		anyOK = true
		for _, it := range b.Items {
			r := d.cfg.Registers[it.Index]
			var text string
			var derr error
			if b.Table.IsBit() {
				text = "0"
				if bd.bits[it.Offset] {
					text = "1"
				}
			} else {
				n, _ := regs.Words(r.Type)
				var v float64
				v, derr = regs.DecodeRaw(bd.raw[2*it.Offset:2*(it.Offset+n)], r.Type, r.WordOrder)
				if derr == nil {
					text = regs.Format(regs.Apply(v, r.Scale, r.Offset), r.Type, r.Decimals)
				}
			}
			if derr != nil {
				updates = append(updates, upd{r.Name, ValueStatus{Unit: r.Unit, TS: now.Unix(), Error: derr.Error()}})
				continue
			}
			values[r.Name] = text
			updates = append(updates, upd{r.Name, ValueStatus{Value: text, Unit: r.Unit, TS: now.Unix()}})
		}
	}

	if anyOK {
		d.fails = 0
	} else {
		d.fails++
	}
	wasOnline, wasKnown := d.online, d.known
	if anyOK {
		d.online = true
	} else if d.fails >= offlineAfter {
		d.online = false
	}
	// Erst nach offlineAfter Fehlversuchen bzw. beim ersten Erfolg
	// erstmals einen Online-Zustand melden (kein "offline" beim Start, nur
	// weil die allererste Anfrage noch nicht beantwortet ist).
	if anyOK || d.fails >= offlineAfter {
		d.known = true
	}
	if d.known && (!wasKnown || d.online != wasOnline) {
		if d.online {
			log.Printf("bus %s: Geraet %s online", p.cfg.ID, d.cfg.ID)
		} else {
			log.Printf("bus %s: Geraet %s offline (%v)", p.cfg.ID, d.cfg.ID, lastErr)
		}
	}

	errText := ""
	if lastErr != nil {
		errText = lastErr.Error()
	}
	p.reg.updateDevice(d.cfg.ID, func(s *DeviceStatus) {
		s.Online = d.online
		s.LastError = errText
		if anyOK {
			s.LastPoll = now.Unix()
		}
		for _, u := range updates {
			s.Values[u.name] = u.v
		}
	})

	if len(values) > 0 {
		p.sink.PublishValues(d.cfg.ID, values)
	}
	var lp time.Time
	if anyOK {
		lp = now
	}
	if d.known {
		p.sink.PublishDeviceOnline(d.cfg.ID, d.online, lp)
	}
}

func validSlave(s int) error {
	if s < 1 || s > 247 {
		return fmt.Errorf("Modbus-Adresse %d ausserhalb 1..247", s)
	}
	return nil
}

func checkRange(t regs.Table, address, count int) error {
	limit := 125
	if t.IsBit() {
		limit = 2000
	}
	if count < 1 || count > limit {
		return fmt.Errorf("Anzahl %d ausserhalb 1..%d", count, limit)
	}
	if address < 0 || address+count-1 > 65535 {
		return fmt.Errorf("Adressbereich ausserhalb 0..65535")
	}
	return nil
}

func (p *Port) handle(r *request) {
	reply := func(res result) {
		if r.resp != nil {
			r.resp <- res
		}
	}
	switch {
	case r.read != nil:
		res, err := p.diagRead(*r.read)
		reply(result{read: res, err: err})
	case r.write != nil:
		reply(result{err: p.diagWrite(*r.write)})
	case r.scan != nil:
		reply(result{err: p.startScan(*r.scan)})
	case r.set != nil:
		if err := p.applySet(*r.set); err != nil {
			log.Printf("bus %s: Schreibbefehl %s/%s abgelehnt: %v", p.cfg.ID, r.set.device, r.set.register, err)
		}
	}
}

func (p *Port) diagRead(rq ReadRequest) (*ReadResult, error) {
	t, err := regs.ParseTable(rq.Table)
	if err != nil {
		return nil, err
	}
	if err := validSlave(rq.Slave); err != nil {
		return nil, err
	}
	if err := checkRange(t, rq.Address, rq.Count); err != nil {
		return nil, err
	}
	bd, err := p.readBlock(rq.Slave, t, rq.Address, rq.Count)
	if err != nil {
		if note, ok := exceptionNote(err); ok {
			return nil, fmt.Errorf("%v (%s)", err, note)
		}
		return nil, err
	}
	res := &ReadResult{}
	if t.IsBit() {
		res.Bits = bd.bits[:rq.Count]
		return res, nil
	}
	res.RawHex = hex.EncodeToString(bd.raw[:2*rq.Count])
	res.Registers = make([]uint16, rq.Count)
	for i := range res.Registers {
		res.Registers[i] = uint16(bd.raw[2*i])<<8 | uint16(bd.raw[2*i+1])
	}
	return res, nil
}

func (p *Port) write(slave int, t regs.Table, address int, values []uint16, bits []bool) error {
	if p.client == nil {
		return fmt.Errorf("Port nicht geoeffnet")
	}
	if err := p.client.SetUnitId(uint8(slave)); err != nil {
		return err
	}
	var err error
	switch t {
	case regs.Holding:
		switch len(values) {
		case 0:
			return fmt.Errorf("keine Werte")
		case 1:
			err = p.client.WriteRegister(uint16(address), values[0])
		default:
			err = p.client.WriteRegisters(uint16(address), values)
		}
	case regs.Coil:
		switch len(bits) {
		case 0:
			return fmt.Errorf("keine Werte")
		case 1:
			err = p.client.WriteCoil(uint16(address), bits[0])
		default:
			err = p.client.WriteCoils(uint16(address), bits)
		}
	default:
		return fmt.Errorf("%s-Register sind nur lesbar", t)
	}
	p.afterRequest(err)
	return err
}

func (p *Port) diagWrite(rq WriteRequest) error {
	t, err := regs.ParseTable(rq.Table)
	if err != nil {
		return err
	}
	if err := validSlave(rq.Slave); err != nil {
		return err
	}
	n := len(rq.Values)
	if t.IsBit() {
		n = len(rq.Bits)
	}
	if n > 123 {
		return fmt.Errorf("hoechstens 123 Werte pro Schreibzugriff")
	}
	if err := checkRange(t, rq.Address, max(n, 1)); err != nil {
		return err
	}
	log.Printf("bus %s: Diagnose-Schreibzugriff Adresse %d, %s %d (%d Wert(e))", p.cfg.ID, rq.Slave, t, rq.Address, n)
	return p.write(rq.Slave, t, rq.Address, rq.Values, rq.Bits)
}

func parseBool(s string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "1", "true", "on", "ein":
		return true, nil
	case "0", "false", "off", "aus":
		return false, nil
	}
	if f, err := strconv.ParseFloat(strings.TrimSpace(s), 64); err == nil {
		return f != 0, nil
	}
	return false, fmt.Errorf("%q ist kein Schaltwert", s)
}

func (p *Port) applySet(s setRequest) error {
	d, ok := p.byID[s.device]
	if !ok {
		return fmt.Errorf("Geraet unbekannt")
	}
	idx, ok := d.byName[s.register]
	if !ok {
		return fmt.Errorf("Register unbekannt")
	}
	r := d.cfg.Registers[idx]
	if !r.Writable {
		return fmt.Errorf("Register ist nicht als schreibbar freigegeben")
	}
	t := regs.Table(r.Table)
	var err error
	if t.IsBit() {
		var b bool
		if b, err = parseBool(s.payload); err != nil {
			return err
		}
		err = p.write(d.cfg.SlaveID, t, r.Address, nil, []bool{b})
	} else {
		var v float64
		if v, err = strconv.ParseFloat(strings.TrimSpace(strings.Replace(s.payload, ",", ".", 1)), 64); err != nil {
			return fmt.Errorf("%q ist keine Zahl", s.payload)
		}
		var words []uint16
		if words, err = regs.EncodeWords(regs.Unapply(v, r.Scale, r.Offset), r.Type, r.WordOrder); err != nil {
			return err
		}
		err = p.write(d.cfg.SlaveID, t, r.Address, words, nil)
	}
	if err != nil {
		return err
	}
	log.Printf("bus %s: %s/%s = %s geschrieben", p.cfg.ID, s.device, s.register, s.payload)
	d.next = time.Now() // sofort neu lesen, damit der Status-Topic den neuen Wert zeigt
	return nil
}

// ── Bus-Scan ───────────────────────────────────────────────────────────────

func (p *Port) startScan(rq ScanRequest) error {
	if p.scan != nil {
		return fmt.Errorf("auf Port %s laeuft bereits ein Scan", p.cfg.ID)
	}
	t, err := regs.ParseTable(rq.Table)
	if err != nil {
		return err
	}
	if rq.Count <= 0 {
		rq.Count = 1
	}
	if err := checkRange(t, rq.Address, rq.Count); err != nil {
		return err
	}
	if rq.From < 1 {
		rq.From = 1
	}
	if rq.To > 247 || rq.To == 0 {
		rq.To = 247
	}
	if rq.From > rq.To {
		return fmt.Errorf("Bereich %d..%d ungueltig", rq.From, rq.To)
	}
	p.scan = &scanJob{req: rq, table: t, current: rq.From}
	log.Printf("bus %s: Scan Adressen %d..%d (%s %d) gestartet", p.cfg.ID, rq.From, rq.To, t, rq.Address)
	p.reg.updateScan(p.cfg.ID, func(s *ScanStatus) {
		*s = ScanStatus{Port: p.cfg.ID, Running: true, From: rq.From, To: rq.To, Current: rq.From, Found: []ScanHit{}, Started: time.Now().Unix()}
	})
	return nil
}

func (p *Port) scanStep() {
	j := p.scan
	slave := j.current
	bd, err := p.readBlock(slave, j.table, j.req.Address, j.req.Count)
	var hit *ScanHit
	if err == nil {
		hit = &ScanHit{Slave: slave}
		if !j.table.IsBit() {
			for i := 0; i < j.req.Count; i++ {
				hit.Registers = append(hit.Registers, uint16(bd.raw[2*i])<<8|uint16(bd.raw[2*i+1]))
			}
		}
	} else if note, ok := exceptionNote(err); ok {
		hit = &ScanHit{Slave: slave, Note: note}
	}
	j.current++
	done := j.current > j.req.To || p.client == nil
	if hit != nil {
		log.Printf("bus %s: Scan - Adresse %d gefunden %s", p.cfg.ID, slave, hit.Note)
	}
	p.reg.updateScan(p.cfg.ID, func(s *ScanStatus) {
		s.Current = j.current
		if hit != nil {
			s.Found = append(s.Found, *hit)
		}
		if done {
			s.Running = false
			s.Finished = time.Now().Unix()
		}
	})
	if done {
		log.Printf("bus %s: Scan beendet", p.cfg.ID)
		p.scan = nil
	}
}
