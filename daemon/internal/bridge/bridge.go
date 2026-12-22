// Package bridge verbindet die Port-Worker mit MQTT. Reine Uebersetzung,
// keine eigene Logik (Automatisierung bleibt in Loxone) - gleiches Prinzip
// wie bei froniusmqtt.
//
// Topics (Prefix Standard "miraibus/"):
//
//	<prefix>bridge/status                    online/offline (Last Will)
//	<prefix>port/<port>/state                ok/error
//	<prefix>device/<geraet>/online           1/0
//	<prefix>device/<geraet>/last_poll        Unix-Zeit der letzten erfolgreichen Abfrage
//	<prefix>device/<geraet>/state/<wert>     Messwert (retained)
//	<prefix>device/<geraet>/set/<wert>       Schreibbefehl (nur freigegebene Register, ohne Retain senden)
package bridge

import (
	"log"
	"strconv"
	"strings"
	"sync"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"

	"miraibus/internal/bus"
	"miraibus/internal/config"
	"miraibus/internal/mqtttls"
)

// resyncInterval: so oft geht jeder Topic auch unveraendert raus -
// Sicherheitsnetz, falls ein Broker ohne Persistenz neu startet.
const resyncInterval = 5 * time.Minute

type sent struct {
	value string
	at    time.Time
}

type Bridge struct {
	cfg    config.MQTTConfig
	prefix string
	client mqtt.Client
	reg    *bus.Registry

	ports []*bus.Port

	mu sync.Mutex
	// last: was zuletzt tatsaechlich gesendet wurde (Aenderungsfilter).
	// latest: jeweils letzter bekannter Wert aller Topics, auch waehrend der
	// Broker nicht erreichbar ist - wird nach jedem (Re-)Connect komplett
	// neu gesendet (sonst fehlte z.B. ein nur bei Aenderung gemeldeter
	// Port-Zustand, der vor dem ersten Connect entstand).
	last   map[string]sent
	latest map[string]string
}

func New(cfg config.MQTTConfig, reg *bus.Registry) *Bridge {
	return &Bridge{cfg: cfg, prefix: cfg.TopicPrefix, reg: reg, last: map[string]sent{}, latest: map[string]string{}}
}

// SetPorts muss vor Connect aufgerufen werden (Zuordnung Geraet -> Port fuer
// Schreibbefehle).
func (b *Bridge) SetPorts(ports []*bus.Port) { b.ports = ports }

// Connect startet den Verbindungsaufbau im Hintergrund - der Bus laeuft auch
// ohne Broker weiter (Werte bleiben in der Web-UI sichtbar).
func (b *Bridge) Connect() {
	if b.cfg.Host == "" {
		return
	}
	statusTopic := b.prefix + "bridge/status"
	opts := mqtt.NewClientOptions()
	opts.AddBroker(b.cfg.Broker())
	if b.cfg.TLS {
		tc, err := mqtttls.Config(b.cfg.CAFile, b.cfg.Servername)
		if err != nil {
			// Ohne lesbares Zertifikat lieber gar nicht verbinden als
			// heimlich auf Klartext zurueckfallen.
			log.Printf("mqtt: TLS aktiviert, aber %v - bitte Zertifikat in der Web-UI (Seite MQTT) neu hochladen", err)
			return
		}
		opts.SetTLSConfig(tc)
	}
	opts.SetClientID(b.cfg.ClientID)
	if b.cfg.Username != "" {
		opts.SetUsername(b.cfg.Username)
		opts.SetPassword(b.cfg.Password)
	}
	opts.SetWill(statusTopic, "offline", 1, true)
	opts.SetAutoReconnect(true)
	opts.SetConnectRetry(true)
	opts.SetConnectRetryInterval(5 * time.Second)
	opts.SetOnConnectHandler(func(c mqtt.Client) {
		log.Printf("mqtt: verbunden (%s)", b.cfg.Broker())
		b.reg.SetMQTTConnected(true)
		c.Publish(statusTopic, 1, true, "online")
		c.Subscribe(b.prefix+"device/+/set/+", 1, b.onSet)
		// Nach (Re-)Connect alle bekannten Werte neu senden.
		now := time.Now()
		b.mu.Lock()
		snapshot := make(map[string]string, len(b.latest))
		b.last = make(map[string]sent, len(b.latest))
		for t, v := range b.latest {
			snapshot[t] = v
			b.last[t] = sent{v, now}
		}
		b.mu.Unlock()
		for t, v := range snapshot {
			c.Publish(t, 0, true, v)
		}
	})
	opts.SetConnectionLostHandler(func(c mqtt.Client, err error) {
		log.Printf("mqtt: Verbindung verloren: %v", err)
		b.reg.SetMQTTConnected(false)
	})
	b.client = mqtt.NewClient(opts)
	go func() {
		t := b.client.Connect()
		t.Wait()
		if err := t.Error(); err != nil {
			log.Printf("mqtt: Verbindung fehlgeschlagen: %v", err)
		}
	}()
}

func (b *Bridge) Disconnect() {
	if b.client == nil {
		return
	}
	if b.client.IsConnected() {
		b.client.Publish(b.prefix+"bridge/status", 1, true, "offline").WaitTimeout(time.Second)
	}
	b.client.Disconnect(500)
}

func (b *Bridge) onSet(c mqtt.Client, msg mqtt.Message) {
	rest := strings.TrimPrefix(msg.Topic(), b.prefix)
	parts := strings.Split(rest, "/")
	if len(parts) != 4 || parts[0] != "device" || parts[2] != "set" {
		return
	}
	dev, reg := parts[1], parts[3]
	// Retained-Befehle verwerfen: sie wuerden sonst bei jedem Reconnect
	// erneut ins Geraet geschrieben (gleiche Regel wie bei froniusmqtt).
	if msg.Retained() {
		log.Printf("mqtt: retained %s ignoriert - Befehle bitte ohne Retain-Flag senden", msg.Topic())
		return
	}
	for _, p := range b.ports {
		if p.HasDevice(dev) {
			if err := p.Set(dev, reg, string(msg.Payload())); err != nil {
				log.Printf("mqtt: %s verworfen: %v", msg.Topic(), err)
			}
			return
		}
	}
	log.Printf("mqtt: %s - Geraet %q unbekannt oder deaktiviert", msg.Topic(), dev)
}

// publish sendet retained, aber nur bei Aenderung (oder alle resyncInterval).
func (b *Bridge) publish(topic, value string) {
	if b.client == nil {
		return
	}
	now := time.Now()
	b.mu.Lock()
	b.latest[topic] = value
	if !b.client.IsConnected() {
		b.mu.Unlock()
		return
	}
	prev, ok := b.last[topic]
	if ok && prev.value == value && now.Sub(prev.at) < resyncInterval {
		b.mu.Unlock()
		return
	}
	b.last[topic] = sent{value, now}
	b.mu.Unlock()
	b.client.Publish(topic, 0, true, value)
}

// ── bus.Sink ───────────────────────────────────────────────────────────────

func (b *Bridge) PublishValues(deviceID string, values map[string]string) {
	base := b.prefix + "device/" + deviceID + "/state/"
	for name, v := range values {
		b.publish(base+name, v)
	}
}

func (b *Bridge) PublishDeviceOnline(deviceID string, online bool, lastPoll time.Time) {
	base := b.prefix + "device/" + deviceID + "/"
	v := "0"
	if online {
		v = "1"
	}
	b.publish(base+"online", v)
	if !lastPoll.IsZero() {
		b.publish(base+"last_poll", strconv.FormatInt(lastPoll.Unix(), 10))
	}
}

func (b *Bridge) PublishPortState(portID, state string) {
	b.publish(b.prefix+"port/"+portID+"/state", state)
}
