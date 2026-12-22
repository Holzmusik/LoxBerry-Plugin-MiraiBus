// miraibus: Feldbusse fuer Fremdgeraete -> MQTT (zuerst RS485/Modbus RTU,
// spaeter 1-Wire, CAN, ...). Teil des Mirai-Oekosystems; welche
// Schnittstellen es gibt und wem sie gehoeren, kommt aus hardware.json des
// Plattform-Plugins MiraiBase (MIRAIBUS_HARDWARE, optional).
// Konfigurationsdatei ueber MIRAIBUS_CONFIG (Default: relativer Pfad
// "config.json", siehe systemd-Unit) - gleiches Env-Var-Muster wie bei
// froniusmqtt/EaseeMQTT.
//
// Unterbefehle fuer api.cgi:
//
//	miraibus encrypt <config>   Klartext von STDIN -> Chiffrat (STDOUT)
//	miraibus decrypt <config>   Chiffrat von STDIN -> Klartext
//	miraibus validate <config> [hardware.json]  prueft config.json, Warnungen als JSON
//	miraibus ca-import <datei> <ziel> [host]     MQTT-TLS: Zertifikat pruefen und ablegen
//	miraibus ca-info <datei>                     MQTT-TLS: Zertifikat beschreiben
//	miraibus mqtt-test <config>                  MQTT: Verbindungstest mit gespeicherten Einstellungen
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"

	"miraibus/internal/api"
	"miraibus/internal/bridge"
	"miraibus/internal/bus"
	"miraibus/internal/config"
)

func runCrypto(mode, cfgPath string) {
	reader := bufio.NewReader(os.Stdin)
	input, _ := reader.ReadString('\n')
	input = strings.TrimRight(input, "\r\n")
	var out string
	var err error
	switch mode {
	case "encrypt":
		out, err = config.Encrypt(cfgPath, input)
	case "decrypt":
		var ok bool
		out, ok = config.Decrypt(cfgPath, input)
		if !ok {
			err = fmt.Errorf("kein gueltiges Chiffrat")
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "miraibus "+mode+": "+err.Error())
		os.Exit(1)
	}
	fmt.Println(out)
}

// loadAll liest config.json und wendet hardware.json (falls vorhanden) an.
func loadAll(cfgPath, hwPath string) (*config.Config, []string, error) {
	cfg, warn, err := config.Load(cfgPath)
	if err != nil {
		return nil, nil, err
	}
	hw, err := config.LoadHardware(hwPath)
	if err != nil {
		warn = append(warn, "hardware.json (MiraiBase): "+err.Error()+" - Zuordnung der Schnittstellen wird ignoriert")
	} else {
		warn = append(warn, cfg.ApplyHardware(hw)...)
	}
	return cfg, warn, nil
}

func runValidate(cfgPath, hwPath string) {
	res := struct {
		OK       bool     `json:"ok"`
		Error    string   `json:"error,omitempty"`
		Warnings []string `json:"warnings"`
	}{Warnings: []string{}}
	_, warn, err := loadAll(cfgPath, hwPath)
	if err != nil {
		res.Error = err.Error()
	} else {
		res.OK = true
		if warn != nil {
			res.Warnings = warn
		}
	}
	json.NewEncoder(os.Stdout).Encode(res)
}

func main() {
	log.SetFlags(log.LstdFlags)

	if len(os.Args) >= 3 {
		switch os.Args[1] {
		case "encrypt", "decrypt":
			runCrypto(os.Args[1], os.Args[2])
			return
		case "ca-info":
			runCAInfo(os.Args[2])
			return
		case "mqtt-test":
			runMQTTTest(os.Args[2])
			return
		case "ca-import":
			if len(os.Args) >= 4 {
				host := ""
				if len(os.Args) >= 5 {
					host = os.Args[4]
				}
				runCAImport(os.Args[2], os.Args[3], host)
				return
			}
		case "validate":
			hw := os.Getenv("MIRAIBUS_HARDWARE")
			if len(os.Args) >= 4 {
				hw = os.Args[3]
			}
			runValidate(os.Args[2], hw)
			return
		}
	}

	cfgPath := os.Getenv("MIRAIBUS_CONFIG")
	if cfgPath == "" {
		cfgPath = "config.json"
	}
	cfg, warnings, err := loadAll(cfgPath, os.Getenv("MIRAIBUS_HARDWARE"))
	if err != nil {
		log.Fatalf("Konfiguration konnte nicht geladen werden: %v", err)
	}
	for _, w := range warnings {
		log.Printf("config: %s", w)
	}
	token, err := config.LoadOrCreateToken(cfgPath)
	if err != nil {
		log.Fatalf("%v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	reg := bus.NewRegistry()
	br := bridge.New(cfg.MQTT, reg)

	var ports []*bus.Port
	for _, pc := range cfg.Ports {
		if pc.Enabled {
			ports = append(ports, bus.NewPort(pc, cfg.Devices, reg, br))
		}
	}
	br.SetPorts(ports)
	br.Connect()
	defer br.Disconnect()

	log.Printf("miraibus gestartet - %d aktive(r) Port(s), %d Geraet(e), MQTT %s, Prefix %q",
		len(ports), len(cfg.Devices), cfg.MQTT.Broker(), cfg.MQTT.TopicPrefix)
	if len(ports) == 0 {
		log.Print("Hinweis: kein Port aktiv - in der Web-UI unter \"Ports\" einrichten")
	}

	var wg sync.WaitGroup
	for _, p := range ports {
		wg.Add(1)
		go func(p *bus.Port) {
			defer wg.Done()
			p.Run(ctx)
		}(p)
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		api.New(cfg.API.Listen, token, reg, ports).Run(ctx)
	}()

	<-ctx.Done()
	wg.Wait()
	log.Println("miraibus beendet")
}
