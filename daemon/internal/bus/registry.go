package bus

import (
	"encoding/json"
	"sort"
	"sync"
	"time"
)

// Registry haelt den aktuellen Zustand aller Ports/Geraete fuer die Web-UI
// (GET /status der lokalen API). Wird von den Port-Workern geschrieben und
// von der API gelesen - daher eigener Mutex, keine Kopplung an den Bus-Takt.

type PortStatus struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Device   string `json:"device"`
	State    string `json:"state"` // opening, ok, error
	Error    string `json:"error,omitempty"`
	Requests uint64 `json:"requests"`
	Errors   uint64 `json:"errors"`
	Since    int64  `json:"since"`
}

type ValueStatus struct {
	Value string `json:"value"`
	Unit  string `json:"unit,omitempty"`
	TS    int64  `json:"ts"`
	Error string `json:"error,omitempty"`
}

type DeviceStatus struct {
	ID        string                 `json:"id"`
	Name      string                 `json:"name"`
	Port      string                 `json:"port"`
	Slave     int                    `json:"slave"`
	Online    bool                   `json:"online"`
	LastPoll  int64                  `json:"last_poll"`
	LastError string                 `json:"last_error,omitempty"`
	Values    map[string]ValueStatus `json:"values"`
}

type ScanHit struct {
	Slave     int      `json:"slave"`
	Registers []uint16 `json:"registers,omitempty"`
	Note      string   `json:"note,omitempty"`
}

type ScanStatus struct {
	Port     string    `json:"port"`
	Running  bool      `json:"running"`
	From     int       `json:"from"`
	To       int       `json:"to"`
	Current  int       `json:"current"`
	Found    []ScanHit `json:"found"`
	Started  int64     `json:"started"`
	Finished int64     `json:"finished,omitempty"`
}

type Registry struct {
	mu      sync.RWMutex
	started time.Time
	ports   map[string]*PortStatus
	devices map[string]*DeviceStatus
	scans   map[string]*ScanStatus
	mqtt    bool
}

func NewRegistry() *Registry {
	return &Registry{
		started: time.Now(),
		ports:   map[string]*PortStatus{},
		devices: map[string]*DeviceStatus{},
		scans:   map[string]*ScanStatus{},
	}
}

func (r *Registry) updatePort(id string, fn func(*PortStatus)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	p, ok := r.ports[id]
	if !ok {
		p = &PortStatus{ID: id}
		r.ports[id] = p
	}
	fn(p)
}

func (r *Registry) updateDevice(id string, fn func(*DeviceStatus)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	d, ok := r.devices[id]
	if !ok {
		d = &DeviceStatus{ID: id, Values: map[string]ValueStatus{}}
		r.devices[id] = d
	}
	fn(d)
}

func (r *Registry) updateScan(port string, fn func(*ScanStatus)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	s, ok := r.scans[port]
	if !ok {
		s = &ScanStatus{Port: port}
		r.scans[port] = s
	}
	fn(s)
}

// SetMQTTConnected wird vom MQTT-Teil gemeldet (nur fuer die Statusanzeige).
func (r *Registry) SetMQTTConnected(ok bool) {
	r.mu.Lock()
	r.mqtt = ok
	r.mu.Unlock()
}

// Scan liefert eine Kopie des Scan-Zustands eines Ports.
func (r *Registry) Scan(port string) ScanStatus {
	r.mu.RLock()
	defer r.mu.RUnlock()
	s, ok := r.scans[port]
	if !ok {
		return ScanStatus{Port: port, Found: []ScanHit{}}
	}
	c := *s
	c.Found = append([]ScanHit{}, s.Found...)
	return c
}

// JSON serialisiert einen konsistenten Schnappschuss (sortiert, damit die
// Web-UI stabile Reihenfolgen anzeigt).
func (r *Registry) JSON() ([]byte, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := struct {
		Started int64          `json:"started"`
		MQTT    bool           `json:"mqtt_connected"`
		Ports   []PortStatus   `json:"ports"`
		Devices []DeviceStatus `json:"devices"`
	}{Started: r.started.Unix(), MQTT: r.mqtt, Ports: []PortStatus{}, Devices: []DeviceStatus{}}
	for _, p := range r.ports {
		out.Ports = append(out.Ports, *p)
	}
	for _, d := range r.devices {
		c := *d
		c.Values = make(map[string]ValueStatus, len(d.Values))
		for k, v := range d.Values {
			c.Values[k] = v
		}
		out.Devices = append(out.Devices, c)
	}
	sort.Slice(out.Ports, func(i, j int) bool { return out.Ports[i].ID < out.Ports[j].ID })
	sort.Slice(out.Devices, func(i, j int) bool { return out.Devices[i].ID < out.Devices[j].ID })
	return json.Marshal(out)
}
