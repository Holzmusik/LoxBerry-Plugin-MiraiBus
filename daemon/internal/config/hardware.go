package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// OwnerName ist der Name, unter dem MiraiBus in hardware.json als Besitzer
// einer Schnittstelle eingetragen wird (= NAME aus plugin.cfg).
const OwnerName = "miraibus"

// HardwareInterface / Hardware: Uebergabedatei hardware.json des
// Plattform-Plugins MiraiBase (Schema siehe dessen README). MiraiBus liest
// daraus nur, welche Schnittstellen es gibt und wem sie gehoeren.
type HardwareInterface struct {
	ID        string `json:"id"`
	Type      string `json:"type"` // rs485, can, onewire, knx-tp, ...
	Label     string `json:"label"`
	Device    string `json:"device,omitempty"`    // serielle Schnittstellen
	Interface string `json:"interface,omitempty"` // Netzwerk-Schnittstellen (can0)
	Direction string `json:"direction,omitempty"` // auto, rts
	Owner     string `json:"owner"`               // Plugin-Name oder "" = frei
}

type Hardware struct {
	Schema  int `json:"schema"`
	Profile struct {
		ID    string `json:"id"`
		Label string `json:"label"`
	} `json:"profile"`
	Interfaces []HardwareInterface `json:"interfaces"`
}

// LoadHardware liest hardware.json. Fehlt die Datei (MiraiBase nicht
// installiert, z.B. reiner USB-Betrieb), ist das kein Fehler: nil, nil.
func LoadHardware(path string) (*Hardware, error) {
	if path == "" {
		return nil, nil
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var hw Hardware
	if err := json.Unmarshal(data, &hw); err != nil {
		return nil, fmt.Errorf("%s ist kein gueltiges JSON: %w", path, err)
	}
	if hw.Schema != 1 {
		return nil, fmt.Errorf("%s: Schema-Version %d unbekannt (MiraiBus versteht 1) - MiraiBus aktualisieren", path, hw.Schema)
	}
	return &hw, nil
}

func sameDevice(a, b string) bool {
	if a == b {
		return true
	}
	ra, errA := filepath.EvalSymlinks(a)
	rb, errB := filepath.EvalSymlinks(b)
	return errA == nil && errB == nil && ra == rb
}

// ApplyHardware setzt "ein Port, ein Besitzer" ueber Plugin-Grenzen durch:
// Ein Port, dessen Schnittstelle in MiraiBase einem ANDEREN Plugin
// zugewiesen ist, wird deaktiviert. Freie (owner "") und nicht in
// hardware.json gefuehrte Schnittstellen (USB-Adapter) bleiben nutzbar.
func (c *Config) ApplyHardware(hw *Hardware) []string {
	if hw == nil {
		return nil
	}
	var warn []string
	for i := range c.Ports {
		p := &c.Ports[i]
		if !p.Enabled {
			continue
		}
		for _, it := range hw.Interfaces {
			if it.Device == "" || !sameDevice(p.Device, it.Device) {
				continue
			}
			if it.Owner != "" && it.Owner != OwnerName {
				warn = append(warn, fmt.Sprintf("Port %q: %s ist in MiraiBase dem Plugin %q zugewiesen - Port deaktiviert", p.ID, p.Device, it.Owner))
				p.Enabled = false
			}
			break
		}
	}
	return warn
}
