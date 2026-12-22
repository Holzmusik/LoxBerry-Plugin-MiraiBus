module miraibus

go 1.24.0

// Versionen gegen pkg.go.dev geprueft (Stand 2026-12-22):
// - paho.mqtt.golang v1.5.1: identisch zu froniusmqtt/EaseeMQTT
// - simonvetter/modbus v1.6.4 (2025-11-06, MIT): Modbus-RTU-Client,
//   zieht github.com/goburrow/serial nach (go mod tidy in postroot.sh)
require (
	github.com/eclipse/paho.mqtt.golang v1.5.1
	github.com/simonvetter/modbus v1.6.4
)

require (
	github.com/goburrow/serial v0.1.0 // indirect
	github.com/gorilla/websocket v1.5.3 // indirect
	golang.org/x/net v0.44.0 // indirect
	golang.org/x/sync v0.17.0 // indirect
)
