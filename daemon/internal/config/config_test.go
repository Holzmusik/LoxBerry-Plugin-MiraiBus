package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func load(t *testing.T, js string) (*Config, []string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(js), 0o600); err != nil {
		t.Fatal(err)
	}
	c, w, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	return c, w
}

func TestDefaultsAndDrops(t *testing.T) {
	c, warn := load(t, `{
	  "ports": [
	    {"id":"rs485-1","device":"/dev/ttySC0","enabled":true},
	    {"id":"rs485-2","device":"/dev/ttySC0","enabled":true},
	    {"id":"boese","device":"/etc/passwd","enabled":true},
	    {"id":"usb","device":"/dev/serial/by-id/usb-FTDI_FT232R_USB_UART_A10KZP3L-if00-port0","baud":19200,"parity":"e"}
	  ],
	  "devices": [
	    {"id":"zaehler","port":"rs485-1","slave_id":1,"enabled":true,"registers":[
	      {"name":"power","table":"input","address":52,"type":"float32"},
	      {"name":"power","table":"input","address":54,"type":"float32"},
	      {"name":"bad type","table":"input","address":0},
	      {"name":"relay","table":"coil","address":0,"type":"uint16"},
	      {"name":"ro","table":"input","address":1,"writable":true}
	    ]},
	    {"id":"weg","port":"gibtsnicht","slave_id":1},
	    {"id":"adr","port":"rs485-1","slave_id":0}
	  ],
	  "mqtt": {"host":"localhost","topic_prefix":"mb"}
	}`)
	if len(c.Ports) != 3 {
		t.Fatalf("Ports: %+v", c.Ports)
	}
	p := c.Ports[0]
	if p.Baud != 9600 || p.Parity != "N" || p.DataBits != 8 || p.StopBits != 1 || p.TimeoutMs != 500 {
		t.Errorf("Port-Standardwerte: %+v", p)
	}
	if c.Ports[1].Enabled {
		t.Error("zweiter Port auf demselben Device muss deaktiviert werden")
	}
	if c.Ports[2].Parity != "E" || c.Ports[2].Baud != 19200 {
		t.Errorf("USB-Port: %+v", c.Ports[2])
	}
	if len(c.Devices) != 1 {
		t.Fatalf("Geraete: %+v", c.Devices)
	}
	d := c.Devices[0]
	if d.PollIntervalSeconds != 10 || len(d.Registers) != 2 {
		t.Errorf("Geraet: %+v", d)
	}
	if d.Registers[0].WordOrder != "abcd" || d.Registers[0].Scale != 1 {
		t.Errorf("Register-Standardwerte: %+v", d.Registers[0])
	}
	if d.Registers[1].Writable || d.Registers[1].Type != "uint16" {
		t.Errorf("Input-Register darf nicht schreibbar sein: %+v", d.Registers[1])
	}
	if c.MQTT.TopicPrefix != "mb/" || c.API.Listen != "127.0.0.1:8571" {
		t.Errorf("MQTT/API: %+v %+v", c.MQTT, c.API)
	}
	joined := strings.Join(warn, "\n")
	for _, want := range []string{"/etc/passwd", "einen Besitzer", "doppelt", "gibtsnicht", "1..247", "bool"} {
		if !strings.Contains(joined, want) {
			t.Errorf("Warnung mit %q fehlt:\n%s", want, joined)
		}
	}
}

func TestNoBrokerWarning(t *testing.T) {
	_, warn := load(t, `{}`)
	if len(warn) != 1 || !strings.Contains(warn[0], "MQTT") {
		t.Errorf("erwartet genau die MQTT-Warnung: %v", warn)
	}
}

func TestToken(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	a, err := LoadOrCreateToken(path)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := LoadOrCreateToken(path)
	if a != b || len(a) != 48 {
		t.Errorf("Token nicht stabil: %q %q", a, b)
	}
}

func TestApplyHardware(t *testing.T) {
	dir := t.TempDir()
	hwPath := filepath.Join(dir, "hardware.json")
	if hw, err := LoadHardware(hwPath); hw != nil || err != nil {
		t.Fatalf("fehlende hardware.json muss nil,nil liefern: %v %v", hw, err)
	}
	os.WriteFile(hwPath, []byte(`{"schema":1,"profile":{"id":"x"},"interfaces":[
	  {"id":"rs485-1","type":"rs485","device":"/dev/ttySC0","owner":"miraibus"},
	  {"id":"rs485-2","type":"rs485","device":"/dev/ttySC1","owner":"anderes"},
	  {"id":"rs485-3","type":"rs485","device":"/dev/ttySC2","owner":""}]}`), 0o600)
	hw, err := LoadHardware(hwPath)
	if err != nil {
		t.Fatal(err)
	}
	c := &Config{Ports: []PortConfig{
		{ID: "a", Device: "/dev/ttySC0", Enabled: true},
		{ID: "b", Device: "/dev/ttySC1", Enabled: true},
		{ID: "c", Device: "/dev/ttySC2", Enabled: true},
		{ID: "d", Device: "/dev/ttyUSB0", Enabled: true},
	}}
	warn := c.ApplyHardware(hw)
	if !c.Ports[0].Enabled || c.Ports[1].Enabled || !c.Ports[2].Enabled || !c.Ports[3].Enabled || len(warn) != 1 {
		t.Errorf("Zuordnung falsch: %+v %v", c.Ports, warn)
	}
	os.WriteFile(hwPath, []byte(`{"schema":2}`), 0o600)
	if _, err := LoadHardware(hwPath); err == nil {
		t.Error("unbekannte Schema-Version muss ein Fehler sein")
	}
}
