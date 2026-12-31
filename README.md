# MiraiBus (LoxBerry-Plugin)

Feldbusse für Fremdgeräte im Mirai-Ökosystem: macht RS485-Geräte über MQTT
nutzbar. Version 0.1 kann **Modbus RTU** (z. B. Stromzähler); 1-Wire, CAN und
M-Bus folgen.

MiraiBus ist das Fach-Plugin für Busse. Die Hardware selbst (Profil,
`config.txt`, welche Schnittstelle zu welchem Plugin gehört) verwaltet das
Plattform-Plugin **MiraiBase**. MiraiBus läuft aber auch **ohne MiraiBase**,
z. B. mit einem USB-RS485-Adapter.

## Grundprinzipien

- **Ein Port, ein Besitzer:** Jede serielle Schnittstelle wird von genau einem
  Worker im Dienst `miraibus` geöffnet. Zyklische Abfragen,
  MQTT-Schreibbefehle, Diagnose und Bus-Scan laufen nacheinander über ihn.
  Ein zweites Programm am selben Port (z. B. das alte ModbusGateway-Plugin)
  darf nicht gleichzeitig laufen.
- **Nur MQTT**, kein Modbus TCP. Die Logik bleibt in Loxone; das Plugin
  übersetzt nur.
- **Zusammenspiel mit MiraiBase:** Ist MiraiBase installiert, liest MiraiBus
  `config/plugins/miraibase/hardware.json`. Ports, deren Schnittstelle dort
  einem anderen Plugin zugewiesen ist, werden nicht geöffnet. Fehlt die Datei,
  gilt jede Schnittstelle als frei.

## Inbetriebnahme

### Mit USB-RS485-Adapter (ohne MiraiBase)

1. Plugin installieren.
2. Seite **Ports**: USB-Adapter hinzufügen (der Pfad unter
   `/dev/serial/by-id/` bleibt auch nach Umstecken gleich), Baudrate/Parität
   passend zum Gerät einstellen, speichern.
3. Weiter mit **Diagnose**, siehe unten.

### Mit Waveshare RS485 CAN HAT (B)

1. **MiraiBase** installieren, dort Profil „Waveshare RS485 CAN HAT (B)“
   wählen → **In config.txt eintragen** → LoxBerry neu starten.
2. In MiraiBase → **Funktionen**: „RS485 Kanal 1“ an MiraiBus zuweisen
   (Standard), speichern.
3. MiraiBus installieren, Seite **Ports**: „Schnittstellen aus MiraiBase
   übernehmen“.

Ohne MiraiBase geht es auch: die drei Zeilen aus dem Waveshare-Wiki von Hand
in die `config.txt` eintragen und in MiraiBus den Port `/dev/ttySC0` manuell
anlegen.

### Danach

1. Seite **Diagnose**: Bus durchsuchen bzw. einzelne Register lesen, bis die
   Werte plausibel sind.
2. Seite **Geräte**: Gerät aus einer Vorlage (oder leer) anlegen, Register
   prüfen, speichern. Live-Werte erscheinen direkt in der Tabelle.
3. Seite **Loxone-Import**: fertige Befehlserkennungen für das LoxBerry-MQTT-
   Gateway kopieren.

## Topics

```
<prefix>bridge/status                  online / offline (Last Will)
<prefix>port/<port>/state              ok / error
<prefix>device/<gerät>/online          1 / 0
<prefix>device/<gerät>/last_poll       Unix-Zeit der letzten erfolgreichen Abfrage
<prefix>device/<gerät>/state/<wert>    Messwert (retained; bei Änderung, sonst alle 5 min)
<prefix>device/<gerät>/set/<wert>      Schreibbefehl, nur für als schreibbar markierte Register
```

Standard-Prefix: `miraibus/`. Schreibbefehle mit Retain-Flag werden
verworfen (sie würden sonst bei jedem Reconnect erneut ins Gerät geschrieben).
Werte in Anzeige-Einheit; der Faktor wird beim Schreiben zurückgerechnet.

Ein Gerät gilt erst nach 3 komplett fehlgeschlagenen Abfragen in Folge als
offline, einzelne Aussetzer auf dem Bus lösen also keinen Alarm aus.

## MQTT über TLS

Wie bei abfallio und MiraiBridge: TLS ist opt-in und wird komplett in der
Web-UI eingerichtet (Seite **MQTT → Verschlüsselung**), ohne Terminal.

1. TLS einschalten, TLS-Port eintragen (meist 8883).
2. Bei einem Broker mit selbst ausgestelltem Zertifikat (z. B. LoxBerrys
   Mosquitto) dessen Zertifikat bzw. CA-Datei hochladen. Ohne Upload gelten die
   öffentlichen Zertifizierungsstellen des Systems.
3. Speichern, **Verbindung testen**. Der Test meldet verständlich, was nicht
   passt (Zertifikat nicht vertrauenswürdig, falscher Name, abgelaufen,
   TLS-/Klartext-Port vertauscht, Zugangsdaten falsch, Broker nicht
   erreichbar). Ist das Zertifikat auf einen anderen Namen ausgestellt als
   den eingetragenen Host (typisch: Host `127.0.0.1`, Zertifikat `loxberry`),
   schlägt er den passenden **Zertifikatsnamen** vor.

Zertifikate werden immer geprüft (keine Abkürzung über ungeprüfte
Verbindungen), mindestens TLS 1.2. Das Zertifikat liegt als
`config/plugins/miraibus/mqtt-ca.pem` und übersteht Updates. Ist TLS an, aber
das Zertifikat nicht lesbar, verbindet sich der Dienst nicht, statt heimlich
auf Klartext zurückzufallen.

## Register

| Feld | Bedeutung |
|---|---|
| Typ | `input` (FC04), `holding` (FC03/06/16), `coil` (FC01/05/15), `discrete` (FC02) |
| Adresse | Protokolladresse ab 0. Datenblätter mit 30001/40001-Zählung: entsprechend abziehen |
| Datentyp | `uint16`, `int16`, `uint32`, `int32`, `float32`, `uint64`, `int64`, `float64`; bei Coils/diskret immer `bool` |
| Wortfolge | `abcd` (Standard), `cdab` (Wort getauscht, häufig bei Zählern), `badc`, `dcba` |
| Faktor/Offset | Anzeigewert = Rohwert × Faktor + Offset |
| Lücke mitlesen | wie viele unbenutzte Register zwischen zwei Werten in einer Anfrage mitgelesen werden dürfen (0 = sicher für Geräte, die bei undefinierten Adressen einen Fehler melden) |

Vorlagen liegen in `templates/devices/*.json`. Beim Anlegen eines Geräts wird
die Registertabelle in die Konfiguration kopiert; spätere Änderungen an einer
Vorlage wirken also nicht auf schon angelegte Geräte. Die Vorlage
**Eastron SDM630** ist nach dem Herstellerdokument eingetragen, aber noch
nicht an einem echten Zähler geprüft. Die Vorlage **Growatt Wechselrichter**
(einphasig, 1 Strang) stammt aus einer laufenden Loxone-Anlage und ist mit
MiraiBus am Gerät geprüft (Messwerte und Leistungsbegrenzung); am Port 1000 ms Timeout und 300 ms
Pause einstellen. Nachts schläft der Wechselrichter, das Gerät steht dann auf
offline.

## Aufbau

| Teil | Aufgabe |
|---|---|
| `daemon/` | Go-Dienst `miraibus` (wird bei der Installation auf dem LoxBerry gebaut) |
| `daemon/internal/bus` | Port-Worker: Abfragen, Schreiben, Diagnose, Scan |
| `daemon/internal/regs` | Datentypen, Wortfolge, Skalierung, Zusammenfassen von Anfragen |
| `daemon/internal/bridge` | MQTT |
| `daemon/internal/mqtttls` | TLS: Zertifikat prüfen/ablegen, Verbindungstest mit Fehlerart |
| `daemon/internal/api` | lokale HTTP-Schnittstelle für die Web-UI (127.0.0.1:8571, Token aus `api.token`) |
| `daemon/internal/config/hardware.go` | liest `hardware.json` von MiraiBase (Schnittstellen-Besitzer) |
| `templates/devices/` | Gerätevorlagen |
| `webfrontend/htmlauth/` | Web-UI (`index.cgi`) und JSON-API (`api.cgi`) |

### Sicherheit

- MiraiBus braucht keine Root-Rechte im Betrieb; der Dienst läuft als
  `loxberry` mit der Gruppe `dialout`.
- `config.json` lässt als Schnittstelle nur `/dev/tty*` und
  `/dev/serial/by-id|by-path/*` zu.
- Die lokale API lauscht nur auf 127.0.0.1 und verlangt das Token.
- Das MQTT-Passwort liegt AES-256-GCM-verschlüsselt in `config.json`
  (gleiches Verfahren wie froniusmqtt/EaseeMQTT).

## Entwicklung

Tests (lokal, mit dem Modbus-TCP-Testserver der Bibliothek als simuliertem
Gerät):

```
cd daemon && go mod tidy && go test ./...
```

`go.sum` wird nicht eingecheckt; `postroot.sh` erzeugt es bei jeder
Installation per `go mod tidy` neu (gleiches Muster wie froniusmqtt).
