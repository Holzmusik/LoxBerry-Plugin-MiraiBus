// Package config liest die einzige Config-Datei des Daemons (config.json).
// Gleiches Muster wie bei froniusmqtt/EaseeMQTT: EINE Datei, von der
// Perl-Web-UI (api.cgi) geschrieben, vom Go-Daemon direkt gelesen.
//
// Anders als bei den Schwester-Plugins fuehrt ein fehlerhafter Port- oder
// Geraete-Eintrag NICHT zum Abbruch des Dienstes: der Eintrag wird mit einer
// Warnung verworfen, alle anderen laufen weiter (ein vertippter Zaehler soll
// nicht den ganzen Bus lahmlegen). Die Warnungen zeigt die Web-UI nach dem
// Speichern an ("miraibus validate").
package config

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"miraibus/internal/regs"
)

// PortConfig ist eine physische serielle Schnittstelle (RS485). Genau ein
// Port-Worker "besitzt" das Device - siehe internal/bus.
type PortConfig struct {
	ID        string `json:"id"`
	Label     string `json:"label"`
	Device    string `json:"device"`
	Enabled   bool   `json:"enabled"`
	Baud      int    `json:"baud"`
	Parity    string `json:"parity"` // "N", "E", "O"
	DataBits  int    `json:"data_bits"`
	StopBits  int    `json:"stop_bits"`
	TimeoutMs int    `json:"timeout_ms"`
	// DelayMs: Pause nach jeder Anfrage. Manche Geraete (z.B. aeltere
	// Zaehler) brauchen nach ihrer Antwort etwas Zeit, bevor die naechste
	// Anfrage auf dem Bus liegen darf.
	DelayMs int `json:"inter_request_delay_ms"`
}

// RegisterConfig ist ein einzelner Wert eines Geraets.
type RegisterConfig struct {
	Name      string  `json:"name"`  // Topic-Suffix, [a-z0-9_]
	Label     string  `json:"label"` // Anzeige in der Web-UI / Loxone-Import
	Unit      string  `json:"unit"`
	Table     string  `json:"table"` // holding, input, coil, discrete
	Address   int     `json:"address"`
	Type      string  `json:"type"`       // uint16, int16, uint32, int32, float32, uint64, int64, float64, bool
	WordOrder string  `json:"word_order"` // abcd (Standard), cdab, badc, dcba
	Scale     float64 `json:"scale"`      // 0 = 1
	Offset    float64 `json:"offset"`
	Decimals  *int    `json:"decimals"` // nil = automatisch
	Writable  bool    `json:"writable"`
}

type DeviceConfig struct {
	ID                  string           `json:"id"`
	Name                string           `json:"name"`
	Port                string           `json:"port"`
	SlaveID             int              `json:"slave_id"`
	Enabled             bool             `json:"enabled"`
	PollIntervalSeconds int              `json:"poll_interval_seconds"`
	Template            string           `json:"template"` // nur Info fuer die Web-UI
	MaxGap              int              `json:"max_gap"`  // siehe regs.Plan
	MaxBlock            int              `json:"max_block"`
	Registers           []RegisterConfig `json:"registers"`
}

type MQTTConfig struct {
	UseLocalBroker bool   `json:"use_local_broker"` // reine UI-Anzeige, vom Daemon ignoriert
	Host           string `json:"host"`
	Port           int    `json:"port"`
	Username       string `json:"username"`
	Password       string `json:"password"`
	TopicPrefix    string `json:"topic_prefix"`
	ClientID       string `json:"client_id"`
	// TLS: opt-in wie in abfallio/MiraiBridge. CAFile = in der Web-UI
	// hochgeladenes Broker-/CA-Zertifikat (leer = System-CAs), Servername =
	// Name, auf den das Broker-Zertifikat ausgestellt ist, falls er nicht
	// zum Host passt (z.B. Host 127.0.0.1, Zertifikat "loxberry").
	TLS        bool   `json:"tls"`
	CAFile     string `json:"tls_ca_file"`
	Servername string `json:"tls_servername"`
}

// Broker: URL fuer paho.
func (m MQTTConfig) Broker() string {
	scheme := "tcp"
	if m.TLS {
		scheme = "ssl"
	}
	return fmt.Sprintf("%s://%s", scheme, net.JoinHostPort(m.Host, strconv.Itoa(m.Port)))
}

// APIConfig: lokale HTTP-Schnittstelle fuer die Web-UI (Live-Werte,
// Diagnose). Standardmaessig nur auf 127.0.0.1 und zusaetzlich per Token
// geschuetzt (siehe internal/api).
type APIConfig struct {
	Listen string `json:"listen"`
}

type Config struct {
	Ports   []PortConfig   `json:"ports"`
	Devices []DeviceConfig `json:"devices"`
	MQTT    MQTTConfig     `json:"mqtt"`
	API     APIConfig      `json:"api"`
}

var (
	idRe   = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,31}$`)
	nameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_]{0,47}$`)
	// Nur echte Geraetepfade - verhindert, dass ueber config.json beliebige
	// Dateien als "serielle Schnittstelle" geoeffnet werden.
	deviceRe = regexp.MustCompile(`^/dev/(tty[A-Za-z0-9]+|serial/by-(id|path)/[A-Za-z0-9._:+-]+)$`)
)

var validBauds = map[int]bool{
	300: true, 600: true, 1200: true, 2400: true, 4800: true, 9600: true, 19200: true,
	38400: true, 57600: true, 115200: true, 230400: true, 460800: true, 921600: true,
}

// Load liest config.json, setzt Standardwerte und verwirft fehlerhafte
// Ports/Geraete/Register mit einer Warnung. error nur, wenn die Datei
// selbst nicht lesbar ist.
func Load(path string) (*Config, []string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, fmt.Errorf("config.json konnte nicht gelesen werden (%s): %w", path, err)
	}
	var c Config
	if err := json.Unmarshal(data, &c); err != nil {
		return nil, nil, fmt.Errorf("config.json ist kein gueltiges JSON (%s): %w", path, err)
	}
	if plain, ok := Decrypt(path, c.MQTT.Password); ok {
		c.MQTT.Password = plain
	}
	warnings := c.normalize()
	return &c, warnings, nil
}

func (c *Config) normalize() []string {
	var warn []string
	w := func(format string, a ...any) { warn = append(warn, fmt.Sprintf(format, a...)) }

	if c.MQTT.Port <= 0 || c.MQTT.Port > 65535 {
		if c.MQTT.TLS {
			c.MQTT.Port = 8883
		} else {
			c.MQTT.Port = 1883
		}
	}
	if c.MQTT.Host != "" && !c.MQTT.TLS {
		w("MQTT: Verbindung unverschluesselt - TLS wird empfohlen (Seite \"MQTT\")")
	}
	if c.MQTT.TLS && c.MQTT.Port == 1883 {
		w("MQTT: TLS ist an, Port ist aber 1883 (ueblich fuer Klartext) - TLS-Port des Brokers ist meist 8883")
	}
	if c.MQTT.TopicPrefix == "" {
		c.MQTT.TopicPrefix = "miraibus/"
	}
	if !strings.HasSuffix(c.MQTT.TopicPrefix, "/") {
		c.MQTT.TopicPrefix += "/"
	}
	if c.MQTT.ClientID == "" {
		c.MQTT.ClientID = "miraibus"
	}
	if c.MQTT.Host == "" {
		w("MQTT: kein Broker eingetragen - Werte werden nur in der Web-UI angezeigt, nicht publiziert")
	}
	if c.API.Listen == "" {
		c.API.Listen = "127.0.0.1:8571"
	}

	ports := c.Ports[:0:0]
	portIDs := map[string]bool{}
	devicePaths := map[string]string{}
	for _, p := range c.Ports {
		if !idRe.MatchString(p.ID) {
			w("Port %q: ungueltige ID (erlaubt: a-z, 0-9, _ und -, max. 32 Zeichen) - verworfen", p.ID)
			continue
		}
		if portIDs[p.ID] {
			w("Port %q: ID doppelt vergeben - zweiter Eintrag verworfen", p.ID)
			continue
		}
		if !deviceRe.MatchString(p.Device) {
			w("Port %q: Geraetepfad %q ist keine serielle Schnittstelle unter /dev - verworfen", p.ID, p.Device)
			continue
		}
		if p.Enabled {
			if other, dup := devicePaths[p.Device]; dup {
				w("Port %q: %s wird schon von Port %q benutzt - eine Schnittstelle kann nur einen Besitzer haben, Port deaktiviert", p.ID, p.Device, other)
				p.Enabled = false
			} else {
				devicePaths[p.Device] = p.ID
			}
		}
		if p.Baud == 0 {
			p.Baud = 9600
		}
		if !validBauds[p.Baud] {
			w("Port %q: Baudrate %d nicht unterstuetzt - 9600 verwendet", p.ID, p.Baud)
			p.Baud = 9600
		}
		switch strings.ToUpper(p.Parity) {
		case "", "N":
			p.Parity = "N"
		case "E", "O":
			p.Parity = strings.ToUpper(p.Parity)
		default:
			w("Port %q: Paritaet %q unbekannt - N verwendet", p.ID, p.Parity)
			p.Parity = "N"
		}
		if p.DataBits != 7 && p.DataBits != 8 {
			p.DataBits = 8
		}
		if p.StopBits != 1 && p.StopBits != 2 {
			p.StopBits = 1
		}
		if p.TimeoutMs <= 0 {
			p.TimeoutMs = 500
		}
		if p.TimeoutMs > 10000 {
			p.TimeoutMs = 10000
		}
		if p.DelayMs < 0 {
			p.DelayMs = 0
		}
		if p.DelayMs > 2000 {
			p.DelayMs = 2000
		}
		portIDs[p.ID] = true
		ports = append(ports, p)
	}
	c.Ports = ports

	devs := c.Devices[:0:0]
	devIDs := map[string]bool{}
	for _, d := range c.Devices {
		if !idRe.MatchString(d.ID) {
			w("Geraet %q: ungueltige ID (erlaubt: a-z, 0-9, _ und -, max. 32 Zeichen) - verworfen", d.ID)
			continue
		}
		if devIDs[d.ID] {
			w("Geraet %q: ID doppelt vergeben - zweiter Eintrag verworfen", d.ID)
			continue
		}
		if !portIDs[d.Port] {
			w("Geraet %q: Port %q existiert nicht - verworfen", d.ID, d.Port)
			continue
		}
		if d.SlaveID < 1 || d.SlaveID > 247 {
			w("Geraet %q: Modbus-Adresse %d ausserhalb 1..247 - verworfen", d.ID, d.SlaveID)
			continue
		}
		if d.PollIntervalSeconds <= 0 {
			d.PollIntervalSeconds = 10
		}
		if d.MaxGap < 0 {
			d.MaxGap = 0
		}
		regsOut := d.Registers[:0:0]
		names := map[string]bool{}
		for _, r := range d.Registers {
			if err := normalizeRegister(&r); err != nil {
				w("Geraet %q, Register %q: %v - verworfen", d.ID, r.Name, err)
				continue
			}
			if names[r.Name] {
				w("Geraet %q, Register %q: Name doppelt vergeben - zweiter Eintrag verworfen", d.ID, r.Name)
				continue
			}
			names[r.Name] = true
			regsOut = append(regsOut, r)
		}
		d.Registers = regsOut
		if len(d.Registers) == 0 && d.Enabled {
			w("Geraet %q: keine (gueltigen) Register - es wird nichts abgefragt", d.ID)
		}
		devIDs[d.ID] = true
		devs = append(devs, d)
	}
	c.Devices = devs
	return warn
}

func normalizeRegister(r *RegisterConfig) error {
	if !nameRe.MatchString(r.Name) {
		return fmt.Errorf("ungueltiger Name (erlaubt: a-z, 0-9 und _, max. 48 Zeichen)")
	}
	t, err := regs.ParseTable(r.Table)
	if err != nil {
		return err
	}
	r.Table = string(t)
	if r.Type == "" {
		if t.IsBit() {
			r.Type = "bool"
		} else {
			r.Type = "uint16"
		}
	}
	if err := regs.ValidType(t, r.Type); err != nil {
		return err
	}
	if r.WordOrder == "" {
		r.WordOrder = "abcd"
	}
	if !regs.ValidOrder(r.WordOrder) {
		return fmt.Errorf("Wortreihenfolge %q unbekannt", r.WordOrder)
	}
	n, _ := regs.Words(r.Type)
	if r.Address < 0 || r.Address+n-1 > 65535 {
		return fmt.Errorf("Adresse %d ausserhalb 0..65535", r.Address)
	}
	if r.Scale == 0 {
		r.Scale = 1
	}
	if r.Decimals != nil && (*r.Decimals < 0 || *r.Decimals > 9) {
		r.Decimals = nil
	}
	if r.Writable && (t == regs.Input || t == regs.Discrete) {
		r.Writable = false
	}
	return nil
}

// LoadOrCreateToken liefert das Token, mit dem api.cgi sich gegenueber der
// lokalen HTTP-Schnittstelle des Daemons ausweist. Liegt als api.token
// (0600) neben config.json - beide Seiten laufen als User "loxberry".
func LoadOrCreateToken(configPath string) (string, error) {
	path := filepath.Join(filepath.Dir(configPath), "api.token")
	if data, err := os.ReadFile(path); err == nil {
		if t := strings.TrimSpace(string(data)); len(t) >= 32 {
			return t, nil
		}
	}
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	t := hex.EncodeToString(b)
	if err := os.WriteFile(path, []byte(t+"\n"), 0o600); err != nil {
		return "", fmt.Errorf("api.token konnte nicht geschrieben werden: %w", err)
	}
	return t, nil
}
