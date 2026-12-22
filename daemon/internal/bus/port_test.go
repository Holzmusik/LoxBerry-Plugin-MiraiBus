package bus

import (
	"context"
	"fmt"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/simonvetter/modbus"

	"miraibus/internal/config"
)

// fakeDevice simuliert Modbus-Geraete hinter einem Modbus-TCP-Server der
// Bibliothek: Unit 1 = Testzaehler, Unit 2 antwortet immer mit "illegal
// data address", alle anderen "Gateway: Ziel antwortet nicht" (= kein
// Geraet unter dieser Adresse).
type fakeDevice struct {
	mu      sync.Mutex
	holding map[uint16]uint16
	input   map[uint16]uint16
	coils   map[uint16]bool
	writes  int
}

func (f *fakeDevice) unit(id uint8) error {
	switch id {
	case 1:
		return nil
	case 2:
		return modbus.ErrIllegalDataAddress
	}
	return modbus.ErrGWTargetFailedToRespond
}

func (f *fakeDevice) HandleCoils(r *modbus.CoilsRequest) ([]bool, error) {
	if err := f.unit(r.UnitId); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.IsWrite {
		for i, v := range r.Args {
			f.coils[r.Addr+uint16(i)] = v
		}
		f.writes++
		return nil, nil
	}
	out := make([]bool, r.Quantity)
	for i := range out {
		out[i] = f.coils[r.Addr+uint16(i)]
	}
	return out, nil
}

func (f *fakeDevice) HandleDiscreteInputs(r *modbus.DiscreteInputsRequest) ([]bool, error) {
	return nil, modbus.ErrIllegalFunction
}

func (f *fakeDevice) HandleHoldingRegisters(r *modbus.HoldingRegistersRequest) ([]uint16, error) {
	if err := f.unit(r.UnitId); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.IsWrite {
		for i, v := range r.Args {
			f.holding[r.Addr+uint16(i)] = v
		}
		f.writes++
		return nil, nil
	}
	out := make([]uint16, r.Quantity)
	for i := range out {
		out[i] = f.holding[r.Addr+uint16(i)]
	}
	return out, nil
}

func (f *fakeDevice) HandleInputRegisters(r *modbus.InputRegistersRequest) ([]uint16, error) {
	if err := f.unit(r.UnitId); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]uint16, r.Quantity)
	for i := range out {
		out[i] = f.input[r.Addr+uint16(i)]
	}
	return out, nil
}

type fakeSink struct {
	mu     sync.Mutex
	values map[string]string
	online map[string]bool
	ports  map[string]string
}

func (s *fakeSink) PublishValues(dev string, v map[string]string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, x := range v {
		s.values[dev+"/"+k] = x
	}
}

func (s *fakeSink) PublishDeviceOnline(dev string, online bool, _ time.Time) {
	s.mu.Lock()
	s.online[dev] = online
	s.mu.Unlock()
}

func (s *fakeSink) PublishPortState(port, state string) {
	s.mu.Lock()
	s.ports[port] = state
	s.mu.Unlock()
}

func (s *fakeSink) get(key string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.values[key]
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("Zeitueberschreitung: %s", what)
}

func freePort(t *testing.T) int {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

func TestPortEndToEnd(t *testing.T) {
	fake := &fakeDevice{
		holding: map[uint16]uint16{20: 100},
		// 230.1 als float32 (0x43661999) ab 0, uint32 cdab 100000 ab 10
		input: map[uint16]uint16{0: 0x4366, 1: 0x1999, 10: 0x86A0, 11: 0x0001},
		coils: map[uint16]bool{3: true},
	}
	addr := fmt.Sprintf("127.0.0.1:%d", freePort(t))
	srv, err := modbus.NewServer(&modbus.ServerConfiguration{URL: "tcp://" + addr, Timeout: 30 * time.Second, MaxClients: 2}, fake)
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	defer srv.Stop()

	dev := config.DeviceConfig{
		ID: "zaehler", Name: "Test", Port: "p1", SlaveID: 1, Enabled: true, PollIntervalSeconds: 1, MaxGap: 20,
		Registers: []config.RegisterConfig{
			{Name: "voltage", Table: "input", Address: 0, Type: "float32", WordOrder: "abcd", Scale: 1},
			{Name: "energy", Table: "input", Address: 10, Type: "uint32", WordOrder: "cdab", Scale: 0.01},
			{Name: "setpoint", Table: "holding", Address: 20, Type: "uint16", WordOrder: "abcd", Scale: 0.1, Writable: true},
			{Name: "relay", Table: "coil", Address: 3, Type: "bool", Writable: true},
		},
	}
	reg := NewRegistry()
	sink := &fakeSink{values: map[string]string{}, online: map[string]bool{}, ports: map[string]string{}}
	p := NewPort(config.PortConfig{ID: "p1", Device: "tcp://" + addr, TimeoutMs: 500}, []config.DeviceConfig{dev}, reg, sink)
	if n := len(p.byID["zaehler"].blocks); n != 3 {
		t.Errorf("erwartet 3 Leseanfragen (input, holding, coil), %d", n)
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { p.Run(ctx); close(done) }()
	defer func() { cancel(); <-done }()

	waitFor(t, "erste Werte", func() bool { return sink.get("zaehler/voltage") != "" })
	for k, want := range map[string]string{"voltage": "230.1", "energy": "1000", "setpoint": "10", "relay": "1"} {
		if got := sink.get("zaehler/" + k); got != want {
			t.Errorf("%s: got %q, want %q", k, got, want)
		}
	}
	sink.mu.Lock()
	if !sink.online["zaehler"] || sink.ports["p1"] != "ok" {
		t.Errorf("online/port-state falsch: %v %v", sink.online, sink.ports)
	}
	sink.mu.Unlock()

	// MQTT-Schreibbefehl mit Skalierung: 42.5 / 0.1 = 425
	if err := p.Set("zaehler", "setpoint", "42,5"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "geschriebener Wert", func() bool { return sink.get("zaehler/setpoint") == "42.5" })
	fake.mu.Lock()
	if fake.holding[20] != 425 {
		t.Errorf("Register 20 = %d, want 425", fake.holding[20])
	}
	fake.mu.Unlock()

	if err := p.Set("zaehler", "relay", "aus"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "Coil aus", func() bool { return sink.get("zaehler/relay") == "0" })

	// nicht freigegebenes Register darf nicht geschrieben werden
	fake.mu.Lock()
	before := fake.writes
	fake.mu.Unlock()
	p.Set("zaehler", "voltage", "1")
	p.Set("zaehler", "unbekannt", "1")
	rctx, rcancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer rcancel()
	// Diagnose-Lesen laeuft durch dieselbe Queue - danach sind die Sets sicher verarbeitet
	res, err := p.Read(rctx, ReadRequest{Slave: 1, Table: "holding", Address: 20, Count: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Registers) != 1 || res.Registers[0] != 425 || res.RawHex != "01a9" {
		t.Errorf("Diagnose-Lesen: %+v", res)
	}
	fake.mu.Lock()
	if fake.writes != before {
		t.Errorf("nicht freigegebenes Register wurde geschrieben")
	}
	fake.mu.Unlock()

	if _, err := p.Read(rctx, ReadRequest{Slave: 1, Table: "holding", Address: 0, Count: 200}); err == nil {
		t.Error("200 Register pro Anfrage muessen abgelehnt werden")
	}
	if err := p.Write(rctx, WriteRequest{Slave: 1, Table: "input", Address: 0, Values: []uint16{1}}); err == nil {
		t.Error("Input-Register duerfen nicht schreibbar sein")
	}

	// Scan: Unit 1 antwortet normal, Unit 2 mit Exception (= vorhanden), Unit 3 gar nicht
	if err := p.StartScan(rctx, ScanRequest{From: 1, To: 3, Table: "holding", Address: 20, Count: 1}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "Scan-Ende", func() bool { return !reg.Scan("p1").Running })
	sc := reg.Scan("p1")
	if len(sc.Found) != 2 || sc.Found[0].Slave != 1 || sc.Found[1].Slave != 2 || sc.Found[1].Note == "" {
		t.Errorf("Scan-Ergebnis: %+v", sc.Found)
	}
	if _, err := reg.JSON(); err != nil {
		t.Error(err)
	}
}

func TestPortOpenFailure(t *testing.T) {
	reg := NewRegistry()
	sink := &fakeSink{values: map[string]string{}, online: map[string]bool{}, ports: map[string]string{}}
	p := NewPort(config.PortConfig{ID: "p2", Device: "/dev/ttyGIBTSNICHT", Baud: 9600, DataBits: 8, StopBits: 1, Parity: "N", TimeoutMs: 100}, nil, reg, sink)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { p.Run(ctx); close(done) }()
	rctx, rcancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer rcancel()
	if _, err := p.Read(rctx, ReadRequest{Slave: 1, Table: "holding", Address: 0, Count: 1}); err == nil {
		t.Error("Lesen auf nicht vorhandenem Port muss fehlschlagen")
	}
	cancel()
	<-done
	sink.mu.Lock()
	defer sink.mu.Unlock()
	if sink.ports["p2"] != "error" {
		t.Errorf("Port-Zustand %q, want error", sink.ports["p2"])
	}
}
