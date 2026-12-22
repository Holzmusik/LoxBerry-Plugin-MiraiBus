# Third-Party Notices

Der `miraibus`-Daemon (`daemon/`) bindet folgende Open-Source-Bibliotheken
statisch ein (direkte Abhängigkeiten aus `daemon/go.mod`):

| Modul | Version | Lizenz | Projekt |
|---|---|---|---|
| github.com/eclipse/paho.mqtt.golang | v1.5.1 | EPL-2.0 / EDL-1.0 (dual, Eclipse Foundation) | https://github.com/eclipse/paho.mqtt.golang |
| github.com/simonvetter/modbus | v1.6.4 | MIT | https://github.com/simonvetter/modbus |
| github.com/goburrow/serial (über simonvetter/modbus) | v0.1.0 | MIT | https://github.com/goburrow/serial |

Diese Lizenzen erlauben Nutzung und Weitergabe, auch in kompilierter Form,
solange Copyright-Hinweis und Lizenztext erhalten bleiben.

## Hinweis zu transitiven Abhängigkeiten

`go.sum` ist bewusst nicht im Repo (wird bei jeder Installation per
`go mod tidy` erzeugt, siehe `postroot.sh`). Vollständige Liste lokal:

```
cd daemon && go mod tidy && go list -m all
```
