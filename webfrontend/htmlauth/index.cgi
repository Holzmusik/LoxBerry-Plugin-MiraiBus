#!/usr/bin/perl
# MiraiBus Haupt-UI - eine einzige Single-Page-App. Optik/Struktur 1:1 von
# froniusmqtt/EaseeMQTT uebernommen (Klasse .fm-app -> .mb-app, sonst
# unveraendert) - alle Plugins sollen gleich aussehen und sich gleich
# bedienen. Inhalt: Ports, Modbus-Geraete, Diagnose (Lesen/Schreiben/Scan),
# MQTT, Loxone-Import. Hardware-Profil und config.txt verwaltet das
# Plattform-Plugin MiraiBase; MiraiBus liest nur dessen hardware.json.
use LoxBerry::System;
use LoxBerry::Web;
use CGI;
use strict;
use warnings;

my $cgi = CGI->new;
# Siehe froniusmqtt/index.cgi: lbheader() sendet den HTTP-Header selbst;
# favicon.ico setzt sich gegen LoxBerrys PNG-Favicons durch.
our $htmlhead = '<link rel="icon" type="image/x-icon" href="favicon.ico">';
LoxBerry::Web::lbheader("MiraiBus");
print <<'HTML';
<style>
.mb-app {
  --bg:      var(--lb-bg, #f7f7f7);
  --surface: var(--lb-card-bg, #fff);
  --surf2:   var(--lb-input-bg, #f5f5f5);
  --brd:     var(--lb-border-color, #e5e5e5);
  --txt:     var(--lb-text, #171717);
  --txt2:    var(--lb-text-muted, #737373);
  --acc:     var(--lb-primary, #6dac20);
  --warn:    var(--lb-warning, #ca8a04);
  --danger:  var(--lb-danger, #dc2626);
  --radius:  var(--lb-radius, 12px);
  color: var(--txt); font: 14px/1.5 system-ui, sans-serif;
}
.mb-app, .mb-app * { box-sizing: border-box; margin: 0; padding: 0; }

.mb-app .shell { display: flex; min-height: 640px; background: var(--bg); border-radius: var(--radius); overflow: hidden; border: 1px solid var(--brd); }
.mb-app .sidebar { width: 220px; background: var(--surface); border-right: 1px solid var(--brd); display: flex; flex-direction: column; flex-shrink: 0; }
.mb-app .sidebar-logo { padding: 20px 18px 12px; font-size: 17px; font-weight: 700; color: var(--acc); letter-spacing: -.3px; border-bottom: 1px solid var(--brd); }
.mb-app .sidebar-logo span { color: var(--txt2); font-weight: 400; font-size: 12px; display: block; margin-top: 2px; }
.mb-app .nav { flex: 1; padding: 8px 0; }
.mb-app .nav-item { display: flex; align-items: center; gap: 10px; padding: 10px 18px; cursor: pointer; color: var(--txt2); border-left: 3px solid transparent; transition: all .15s; }
.mb-app .nav-item:hover { color: var(--txt); background: var(--surf2); }
.mb-app .nav-item.active { color: var(--acc); border-left-color: var(--acc); background: rgba(102,205,0,.07); }
.mb-app .main { flex: 1; overflow: hidden; padding: 28px; min-height: 0; display: flex; flex-direction: column; }

.mb-app .page { display: none; }
.mb-app .page.active { display: flex; flex-direction: column; flex: 1; min-height: 0; overflow-y: auto; }
.mb-app h2 { font-size: 18px; font-weight: 600; margin-bottom: 20px; }
.mb-app h3 { font-size: 14px; font-weight: 600; margin-bottom: 14px; color: var(--txt2); text-transform: uppercase; letter-spacing: .5px; }
.mb-app .card { background: var(--surface); border: 1px solid var(--brd); border-radius: var(--radius); padding: 20px; margin-bottom: 16px; }
.mb-app .card.warn { border-color: var(--danger); background: rgba(220,38,38,.06); }
.mb-app .card-title { font-size: 15px; font-weight: 600; margin-bottom: 16px; }
.mb-app .card-title-row { display: flex; align-items: center; justify-content: space-between; margin-bottom: 16px; }
.mb-app .card-title-row .card-title { margin-bottom: 0; }
.mb-app .card-toggle { cursor: pointer; color: var(--txt2); font-size: 12px; user-select: none; }
.mb-app .card-toggle:hover { color: var(--txt); }
.mb-app .log-hidden { display: none; }
.mb-app .hint { font-size: 12px; color: var(--txt2); margin-top: 6px; }
.mb-app .hint.warn { color: var(--danger); font-weight: 500; }

.mb-app select {
  background-color: var(--surf2) !important;
  background-image: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='12' height='12' viewBox='0 0 12 12'%3E%3Cpath fill='%23888' d='M6 8L1 3h10z'/%3E%3C/svg%3E");
  background-repeat: no-repeat; background-position: right 12px center;
  appearance: none; -webkit-appearance: none; -moz-appearance: none;
  border: 1px solid var(--brd) !important; border-radius: 8px; padding: 9px 32px 9px 12px;
  color: var(--txt) !important; font-size: 14px; outline: none; cursor: pointer;
}
.mb-app select:focus { border-color: var(--acc) !important; box-shadow: 0 0 0 3px rgba(102,205,0,.15); }
.mb-app select option { background: var(--surf2) !important; color: var(--txt) !important; }
.mb-app input[type=text], .mb-app input[type=number], .mb-app input[type=password] {
  background: var(--surf2); border: 1px solid var(--brd); border-radius: 8px; padding: 9px 12px; color: var(--txt); font-size: 14px; outline: none;
}
.mb-app input:focus { border-color: var(--acc); }
.mb-app .toggle {
  width: 36px; height: 20px; min-width: 36px; flex-shrink: 0;
  border-radius: 10px; background: var(--surf2); border: 1px solid var(--brd);
  position: relative; cursor: pointer; transition: background .15s, border-color .15s;
}
.mb-app .toggle::after {
  content: ''; position: absolute; top: 1px; left: 1px;
  width: 16px; height: 16px; border-radius: 50%; background: var(--txt2);
  transition: transform .15s, background .15s;
}
.mb-app .toggle[data-checked="true"] { background: var(--acc); border-color: var(--acc); }
.mb-app .toggle[data-checked="true"]::after { transform: translateX(16px); background: #000; }
.mb-app .toggle.toggle-danger[data-checked="true"] { background: var(--danger); border-color: var(--danger); }
.mb-app .checkfield label { flex: 1; cursor: pointer; }

.mb-app .field { margin-bottom: 14px; }
.mb-app .field label { display: block; font-size: 12px; color: var(--txt2); margin-bottom: 5px; }
.mb-app .field input, .mb-app .field select { width: 100%; }
.mb-app .row { display: flex; gap: 12px; }
.mb-app .row .field { flex: 1; }
.mb-app .checkfield { display: flex; align-items: center; gap: 8px; margin-bottom: 14px; }

.mb-app .btn { display: inline-flex; align-items: center; gap: 7px; padding: 9px 16px; border-radius: 8px; border: none; cursor: pointer; font-size: 14px; font-weight: 500; transition: opacity .15s; }
.mb-app .btn:hover { opacity: .85; }
.mb-app .btn-primary { background: var(--acc); color: #000; }
.mb-app .btn-secondary { background: var(--surf2); color: var(--txt); border: 1px solid var(--brd); }
.mb-app .btn-danger { background: var(--danger); color: #fff; }
.mb-app .btn-sm { padding: 6px 12px; font-size: 13px; }
.mb-app .btn-group { display: flex; gap: 10px; margin-top: 18px; margin-bottom: 20px; flex-wrap: wrap; }

.mb-app table.ga-table { width: 100%; border-collapse: collapse; font-size: 13px; }
.mb-app table.ga-table th { text-align: left; color: var(--txt2); font-weight: 600; padding: 6px 8px; border-bottom: 1px solid var(--brd); font-size: 11px; text-transform: uppercase; letter-spacing: .3px; position: sticky; top: 0; background: #1c1c20 !important; z-index: 1; }
.mb-app table.ga-table td { padding: 5px 8px; border-bottom: 1px solid var(--brd); color: var(--txt) !important; }
.mb-app table.ga-table input, .mb-app table.ga-table select { width: 100%; padding: 6px 8px; font-size: 13px; }
.mb-app table.ga-table td.mono { font-variant-numeric: tabular-nums; color: var(--txt2) !important; white-space: nowrap; }
.mb-app .mono { font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; }

.mb-app .badge { font-size: 11px; padding: 3px 8px; border-radius: 20px; background: var(--surf2); color: var(--txt2); border: 1px solid var(--brd); }
.mb-app .status-bar { display: flex; align-items: center; gap: 8px; padding: 10px 14px; background: var(--surf2); border-radius: 8px; margin-bottom: 16px; font-size: 13px; }
.mb-app .status-dot { width: 8px; height: 8px; border-radius: 50%; background: var(--txt2); flex-shrink: 0; }
.mb-app .status-dot.ok { background: var(--acc); }
.mb-app .status-dot.err { background: var(--danger); }
.mb-app pre.log { background: #111; color: #0f0; padding: 12px; border-radius: 8px; overflow: auto; max-height: 45vh; font-size: 12px; }
.mb-app .toast { position: fixed; bottom: 24px; right: 24px; background: var(--surf2); border: 1px solid var(--brd); border-radius: 10px; padding: 12px 18px; font-size: 13px; box-shadow: 0 4px 20px rgba(0,0,0,.5); transform: translateY(80px); opacity: 0; transition: all .25s; z-index: 999; }
.mb-app .toast.show { transform: translateY(0); opacity: 1; }
.mb-app .toast.ok  { border-color: var(--acc); }
.mb-app .toast.err { border-color: var(--danger); }
.mb-app .divider { border: none; border-top: 1px solid var(--brd); margin: 20px 0; }

.mb-app .cat-group { background: var(--surf2); border: 1px solid var(--brd); border-radius: 10px; padding: 12px 14px 14px; margin-top: 10px; }
.mb-app .cat-row { display: flex; align-items: center; gap: 10px; padding: 8px 4px; }
.mb-app .cat-row + .cat-row { border-top: 1px solid var(--brd); }
.mb-app .cat-name { font-weight: 500; }
.mb-app .cat-desc { color: var(--txt2); font-size: 12px; flex: 1; }

@media (max-width: 680px) {
  .mb-app .shell { flex-direction: column; min-height: 0; overflow: visible; border-radius: 0; border: none; }
  .mb-app .sidebar { width: 100%; flex-direction: row; flex-shrink: 0; border-right: none; border-bottom: 1px solid var(--brd); }
  .mb-app .sidebar-logo { display: none; }
  .mb-app .nav { flex-direction: row; padding: 0; overflow-x: auto; }
  .mb-app .nav-item { flex-direction: column; gap: 3px; padding: 10px 14px; font-size: 11px; white-space: nowrap; border-left: none; border-bottom: 3px solid transparent; min-height: 52px; justify-content: center; align-items: center; }
  .mb-app .nav-item.active { border-left-color: transparent; border-bottom-color: var(--acc); }
  .mb-app .main { padding: 16px; overflow-y: visible; display: block; }
  .mb-app .row { flex-direction: column; gap: 0; }
  .mb-app .toast { left: 12px; right: 12px; bottom: 12px; }
}
</style>
<style>
.mb-app .badge.ok  { color: var(--acc); border-color: var(--acc); }
.mb-app .badge.err { color: var(--danger); border-color: var(--danger); }
.mb-app #warnbox { display: none; }
.mb-app #warnbox.show { display: block; }
.mb-app #warnbox ul { margin: 6px 0 0 18px; font-size: 13px; }
.mb-app .dev-head { display: flex; align-items: center; gap: 10px; margin-bottom: 14px; }
.mb-app .dev-head .card-title { margin-bottom: 0; flex: 1; }
.mb-app table.reg-table td { padding: 3px 4px; }
.mb-app table.reg-table input, .mb-app table.reg-table select { padding: 5px 6px; font-size: 12px; min-width: 0; }
.mb-app table.reg-table select { padding-right: 24px; background-position: right 6px center; }
.mb-app .lv { white-space: nowrap; font-variant-numeric: tabular-nums; }
.mb-app .lv.err { color: var(--danger) !important; }
.mb-app .dirty { color: var(--warn); font-size: 12px; font-weight: 500; display: none; margin-top: 4px; }
.mb-app .dirty.show { display: block; }
.mb-app pre.plain { background: var(--surf2); border: 1px solid var(--brd); color: var(--txt); padding: 10px 12px; border-radius: 8px; font-size: 12px; overflow-x: auto; }
</style>

<div class="mb-app" data-enhance="false">
<div class="shell">

<aside class="sidebar">
  <div class="sidebar-logo">MiraiBus<span>Feldbusse &lt;-&gt; MQTT</span><span class="dirty" id="dirty">● ungespeicherte Änderungen</span></div>
  <nav class="nav">
    <div class="nav-item active" data-page="overview">Übersicht</div>
    <div class="nav-item" data-page="ports">Ports</div>
    <div class="nav-item" data-page="devices">Geräte</div>
    <div class="nav-item" data-page="diag">Diagnose</div>
    <div class="nav-item" data-page="mqtt">MQTT</div>
    <div class="nav-item" data-page="loxone">Loxone-Import</div>
    <div class="nav-item" data-page="status">Status</div>
    <div class="nav-item" data-page="debug">Debug</div>
  </nav>
</aside>

<main class="main">

  <div class="card warn" id="warnbox">
    <div class="card-title-row"><div class="card-title">Hinweise zur gespeicherten Konfiguration</div><span class="card-toggle" onclick="hideWarnings()">schließen ✕</span></div>
    <div class="hint">Diese Einträge hat der Dienst beim Prüfen verworfen oder angepasst - alle anderen laufen normal.</div>
    <ul id="warnlist"></ul>
  </div>

  <section id="page-overview" class="page active">
    <h2>Übersicht</h2>
    <div class="card">
      <div class="card-title">Dienst</div>
      <div class="status-bar"><span class="status-dot" id="dot-svc"></span><span id="txt-svc">miraibus ...</span></div>
      <div class="status-bar"><span class="status-dot" id="dot-mqtt"></span><span id="txt-mqtt">MQTT ...</span></div>
    </div>
    <div class="card">
      <div class="card-title-row"><div class="card-title">Hardware (MiraiBase)</div><a class="card-toggle" id="mb-link" href="#" style="display:none">MiraiBase öffnen →</a></div>
      <div class="status-bar"><span class="status-dot" id="dot-hw"></span><span id="txt-hw">...</span></div>
    </div>
    <div class="card">
      <div class="card-title">Ports</div>
      <div id="ov-ports"></div>
    </div>
    <div class="card">
      <div class="card-title">Geräte</div>
      <div id="ov-devices"></div>
    </div>
  </section>

  <section id="page-ports" class="page">
    <h2>Ports</h2>
    <div class="card">
      <div class="hint" id="ports-mb-hint" style="margin-bottom:8px"></div>
      <div class="hint">Jeder Port gehört genau einem Dienst: Solange MiraiBus einen Port benutzt, darf kein anderes Programm (z.B. das alte ModbusGateway-Plugin) dieselbe Schnittstelle öffnen. Alle Geräte an einem Port müssen dieselbe Baudrate/Parität verwenden.</div>
      <div class="btn-group">
        <button class="btn btn-secondary" onclick="adoptMiraiBasePorts()">Schnittstellen aus MiraiBase übernehmen</button>
        <select id="add-usb" data-role="none" style="max-width:360px"></select>
        <button class="btn btn-secondary" onclick="addUsbPort()">USB-Adapter hinzufügen</button>
        <button class="btn btn-secondary" onclick="addManualPort()">Port manuell hinzufügen</button>
      </div>
    </div>
    <div id="ports-list"></div>
    <datalist id="dl-devices"></datalist>
    <div class="btn-group"><button class="btn btn-primary" onclick="saveConfig()">Speichern</button></div>
  </section>

  <section id="page-devices" class="page">
    <h2>Geräte</h2>
    <div class="card">
      <div class="card-title">Gerät hinzufügen</div>
      <div class="row">
        <div class="field"><label>Vorlage</label><select id="add-tpl" data-role="none" onchange="renderTplHint()"></select></div>
        <div class="field"><label>Port</label><select id="add-port" data-role="none"></select></div>
        <div class="field" style="max-width:160px"><label>&nbsp;</label><button class="btn btn-secondary" style="width:100%" onclick="addDevice()">Hinzufügen</button></div>
      </div>
      <div class="hint" id="tpl-hint"></div>
    </div>
    <div id="devices-list"></div>
    <div class="btn-group"><button class="btn btn-primary" onclick="saveConfig()">Speichern</button></div>
  </section>

  <section id="page-diag" class="page">
    <h2>Diagnose</h2>
    <div class="card">
      <div class="hint">Läuft über den Dienst (er ist der einzige Besitzer des Busses) - der Port muss also aktiviert und gespeichert sein. Adressen dezimal oder mit <span class="mono">0x</span> als Hex. Registeradressen sind die Protokolladressen ab 0 (manche Datenblätter zählen ab 1 bzw. 30001/40001 - dann 1 bzw. 30001/40001 abziehen).</div>
    </div>
    <div class="card">
      <div class="card-title">Register lesen</div>
      <div class="row">
        <div class="field"><label>Port</label><select id="d-port" data-role="none" class="diag-port"></select></div>
        <div class="field"><label>Modbus-Adresse (Gerät)</label><input type="text" id="d-slave" data-role="none" value="1"></div>
        <div class="field"><label>Registertyp</label><select id="d-table" data-role="none">
          <option value="input">Input-Register (FC04)</option><option value="holding">Holding-Register (FC03)</option>
          <option value="coil">Coils (FC01)</option><option value="discrete">Diskrete Eingänge (FC02)</option></select></div>
        <div class="field"><label>Startadresse</label><input type="text" id="d-addr" data-role="none" value="0"></div>
        <div class="field"><label>Anzahl</label><input type="text" id="d-count" data-role="none" value="2"></div>
      </div>
      <div class="btn-group"><button class="btn btn-primary" onclick="diagRead()">Lesen</button></div>
      <span class="hint" id="d-status"></span>
      <div id="d-result"></div>
    </div>
    <div class="card">
      <div class="card-title">Register schreiben</div>
      <div class="hint warn">Schreibt direkt ins Gerät - falsche Werte können Geräte-Einstellungen (z.B. Modbus-Adresse oder Baudrate eines Zählers) verstellen.</div>
      <div class="row" style="margin-top:12px">
        <div class="field"><label>Port</label><select id="w-port" data-role="none" class="diag-port"></select></div>
        <div class="field"><label>Modbus-Adresse (Gerät)</label><input type="text" id="w-slave" data-role="none" value="1"></div>
        <div class="field"><label>Registertyp</label><select id="w-table" data-role="none">
          <option value="holding">Holding-Register (FC06/FC16)</option><option value="coil">Coils (FC05/FC15)</option></select></div>
        <div class="field"><label>Startadresse</label><input type="text" id="w-addr" data-role="none" value="0"></div>
        <div class="field"><label>Werte (Komma-getrennt, Rohwerte)</label><input type="text" id="w-values" data-role="none" placeholder="z.B. 1 oder 0x4366,0x1999"></div>
      </div>
      <div class="btn-group"><button class="btn btn-danger" onclick="diagWrite()">Schreiben</button></div>
      <span class="hint" id="w-status"></span>
    </div>
    <div class="card">
      <div class="card-title">Bus durchsuchen</div>
      <div class="hint">Fragt jede Modbus-Adresse im Bereich einmal ab. Ohne Antwort dauert jede Adresse so lange wie der Timeout des Ports (bei 500 ms und 1..247 also gut 2 Minuten). Die regulären Abfragen laufen währenddessen weiter.</div>
      <div class="row" style="margin-top:12px">
        <div class="field"><label>Port</label><select id="s-port" data-role="none" class="diag-port"></select></div>
        <div class="field"><label>Von</label><input type="text" id="s-from" data-role="none" value="1"></div>
        <div class="field"><label>Bis</label><input type="text" id="s-to" data-role="none" value="247"></div>
        <div class="field"><label>Registertyp</label><select id="s-table" data-role="none">
          <option value="holding">Holding-Register</option><option value="input">Input-Register</option></select></div>
        <div class="field"><label>Testregister</label><input type="text" id="s-addr" data-role="none" value="0"></div>
      </div>
      <div class="btn-group"><button class="btn btn-primary" onclick="scanStart()">Scan starten</button></div>
      <span class="hint" id="s-status"></span>
      <div id="s-result"></div>
    </div>
  </section>

  <section id="page-mqtt" class="page">
    <h2>MQTT</h2>
    <div class="card">
      <div class="checkfield"><div class="toggle" id="use_local_broker" onclick="toggleSwitch('use_local_broker')"></div><label onclick="toggleSwitch('use_local_broker')">Lokalen LoxBerry-Broker verwenden</label></div>
      <div class="status-bar" id="local-broker-bar"><span class="status-dot ok"></span><span id="local-broker-info">MQTT-Broker (aus LoxBerry) ...</span></div>
      <div class="hint">Bei aktivem Schalter werden Host/Port/Zugangsdaten bei jedem Speichern automatisch aus LoxBerrys eigener MQTT-Gateway-Konfiguration übernommen.</div>
      <div class="divider"></div>
      <div id="external-broker-fields">
        <div class="row">
          <div class="field"><label>Broker-Host</label><input type="text" id="mqtt_host" data-role="none" placeholder="192.168.1.10"></div>
          <div class="field"><label>Port</label><input type="number" id="mqtt_port" data-role="none" placeholder="1883"></div>
        </div>
        <div class="row">
          <div class="field"><label>Benutzername</label><input type="text" id="mqtt_username" data-role="none"></div>
          <div class="field"><label>Passwort</label><input type="password" id="mqtt_password" data-role="none"></div>
        </div>
      </div>
      <div class="row">
        <div class="field"><label>Topic-Prefix</label><input type="text" id="topic_prefix" data-role="none" placeholder="miraibus/" onchange="markDirty()"></div>
        <div class="field"><label>MQTT-Client-ID</label><input type="text" id="client_id" data-role="none" placeholder="miraibus" onchange="markDirty()"></div>
      </div>
    </div>
    <div class="card">
      <div class="card-title">Verschlüsselung (TLS)</div>
      <div class="checkfield"><div class="toggle" id="mqtt_tls" onclick="toggleSwitch('mqtt_tls')"></div><label onclick="toggleSwitch('mqtt_tls')">MQTT über TLS (verschlüsselt)</label></div>
      <div class="hint">Empfohlen, sobald der Broker einen TLS-Zugang anbietet (meist Port 8883). Ohne TLS gehen Messwerte und Zugangsdaten im Klartext durchs Netz.</div>
      <div id="tls-fields">
        <div class="divider"></div>
        <div class="row">
          <div class="field" style="max-width:160px"><label>TLS-Port</label><input type="number" id="mqtt_tls_port" data-role="none" placeholder="8883" onchange="markDirty()"></div>
          <div class="field"><label>Zertifikatsname (nur falls nötig)</label><input type="text" id="mqtt_tls_servername" data-role="none" placeholder="leer = Broker-Host" onchange="markDirty()"></div>
        </div>
        <div class="hint">Zertifikatsname: nur ausfüllen, wenn das Broker-Zertifikat auf einen anderen Namen ausgestellt ist als den eingetragenen Host (z.B. Host 127.0.0.1, Zertifikat „loxberry“). Der Verbindungstest schlägt den passenden Namen vor.</div>
        <div class="divider"></div>
        <label style="font-size:13px;font-weight:600">Broker- bzw. CA-Zertifikat</label>
        <div id="ca-info" class="hint" style="margin:6px 0">...</div>
        <div class="btn-group">
          <input type="file" id="ca-file" data-role="none" accept=".pem,.crt,.cer,.der" style="display:none" onchange="uploadCa(this)">
          <button class="btn btn-secondary" onclick="document.getElementById('ca-file').click()">Zertifikat hochladen</button>
          <button class="btn btn-secondary" id="btn-ca-remove" onclick="removeCa()">Zertifikat entfernen</button>
        </div>
        <div class="hint">Für einen Broker mit selbst ausgestelltem Zertifikat (z.B. LoxBerrys Mosquitto) dessen Zertifikat bzw. CA-Datei (.crt/.pem) hier hochladen. Ohne hochgeladenes Zertifikat gelten die üblichen öffentlichen Zertifizierungsstellen des Systems. Zertifikate werden immer geprüft.</div>
      </div>
      <div class="divider"></div>
      <div class="btn-group"><button class="btn btn-secondary" onclick="testMqtt()">Verbindung testen</button></div>
      <div class="hint">Der Test nutzt die <strong>gespeicherten</strong> Einstellungen - vorher speichern.</div>
      <div id="mqtt-test-result"></div>
    </div>
    <div class="card">
      <div class="card-title">Topic-Schema</div>
      <pre class="plain">&lt;prefix&gt;bridge/status                  online / offline (Last Will)
&lt;prefix&gt;port/&lt;port&gt;/state              ok / error
&lt;prefix&gt;device/&lt;gerät&gt;/online         1 / 0
&lt;prefix&gt;device/&lt;gerät&gt;/last_poll      Unix-Zeit der letzten erfolgreichen Abfrage
&lt;prefix&gt;device/&lt;gerät&gt;/state/&lt;wert&gt;   Messwert (retained, nur bei Änderung + alle 5 min)
&lt;prefix&gt;device/&lt;gerät&gt;/set/&lt;wert&gt;     Schreibbefehl (nur freigegebene Register, ohne Retain senden)</pre>
    </div>
    <div class="btn-group"><button class="btn btn-primary" onclick="saveConfig()">Speichern</button></div>
  </section>

  <section id="page-loxone" class="page">
    <h2>Loxone-Import</h2>
    <div class="card">
      <div class="card-title">Wie kommen die Topics nach Loxone?</div>
      <div class="hint">
        MiraiBus verbindet sich mit MQTT - Loxone selbst braucht dafür LoxBerrys
        <strong>"MQTT Gateway"</strong> als Vermittler. Dort die Topics einmalig im Tab
        <strong>Abonnements</strong> abonnieren (z.B. <span class="mono" id="lx-sub">miraibus/#</span>).
        Diese Seite erzeugt die fertigen Werte zum Kopieren für Loxone Config
        (Quelle: <a href="https://wiki.loxberry.de/konfiguration/widget_help/widget_mqtt/mqtt_gateway/mqtt_schritt_fur_schritt_mqtt_loxone" target="_blank" rel="noopener">LoxBerry-Wiki</a>).
        Grundlage ist die <strong>gespeicherte</strong> Konfiguration.
      </div>
      <div class="divider"></div>
      <div class="row">
        <div class="field" style="max-width:300px">
          <label>Protokoll im MQTT-Gateway (Tab "Gateway")</label>
          <select id="loxone-protocol" data-role="none" onchange="renderLoxone()">
            <option value="udp">UDP (ein gemeinsamer Eingang für alle Werte)</option>
            <option value="http">HTTP (ein eigener Virtueller Eingang pro Wert)</option>
          </select>
        </div>
        <div class="field" style="max-width:260px">
          <label>Gerät</label>
          <select id="loxone-device" data-role="none" onchange="renderLoxone()"></select>
        </div>
      </div>
    </div>
    <div class="card">
      <div class="card-title">Status-Topics -&gt; Virtuelle Eingänge</div>
      <div class="hint" style="margin-bottom:10px">Pro Zeile ein Loxone-Objekt. Klick in ein Feld wählt den Inhalt komplett aus (Strg+C). <span class="mono">online</span> und <span class="mono">last_poll</span> eignen sich für einen Watchdog in Loxone (stehengebliebene retained Werte erkennen).</div>
      <div style="overflow-x:auto; max-height:420px; overflow-y:auto">
        <table class="ga-table"><thead><tr id="loxone-state-thead"></tr></thead><tbody id="loxone-state-tbody"></tbody></table>
      </div>
    </div>
    <div class="card">
      <div class="card-title">Kommandos -&gt; Virtueller Ausgang + Befehle</div>
      <div class="hint" style="margin-bottom:10px">Immer per UDP: ein Virtueller Ausgang mit Adresse <span class="mono">/dev/udp/&lt;loxberry&gt;/&lt;Gateway-UDP-In-Port, Standard 11884&gt;</span>, darunter je Zeile ein Virtueller Ausgang Befehl. Nur Register, die auf der Seite "Geräte" als schreibbar markiert sind. <span class="mono">&lt;v&gt;</span> ist Loxones Platzhalter für den Analogwert.</div>
      <div style="overflow-x:auto">
        <table class="ga-table"><thead><tr><th>Bezeichnung</th><th>Befehl bei EIN</th><th>Befehl bei AUS</th></tr></thead><tbody id="loxone-cmd-tbody"></tbody></table>
      </div>
    </div>
  </section>

  <section id="page-status" class="page">
    <h2>Status</h2>
    <div class="card">
      <div class="card-title-row">
        <div class="card-title">miraibus</div>
        <span class="card-toggle" id="toggle-svc" onclick="toggleLog('svc')">Log anzeigen v</span>
      </div>
      <div class="status-bar"><span class="status-dot" id="dot-svc2"></span><span id="txt-svc2">...</span></div>
      <pre class="log log-hidden" id="log-svc"></pre>
    </div>
    <div class="btn-group"><button class="btn btn-secondary" onclick="restartService()">Dienst neu starten</button></div>
  </section>

  <section id="page-debug" class="page">
    <h2>Debug</h2>
    <div class="card"><div class="hint">UI-Version: <span id="ui-build"></span> - hilft zu prüfen, ob nach einer Neuinstallation tatsächlich der neue Stand geladen wurde (Browser-Cache!).</div></div>
    <div class="card"><div class="card-title">Web-UI-Anfragen (Browser, dieser Tab)</div><pre class="log" id="log-client"></pre></div>
    <div class="card"><div class="card-title">api.cgi (Server)</div><pre class="log" id="log-api"></pre></div>
  </section>

</main>
</div>
<div class="toast" id="toast"></div>
</div>

<script>
const API = 'api.cgi';
const UI_BUILD = '2026-12-22-01';
console.log('[MiraiBus] index.cgi UI_BUILD=' + UI_BUILD);

// ── Infrastruktur (wie froniusmqtt) ─────────────────────────────────────────
const CLIENT_LOG = [];
function clientLog(line) {
  const ts = new Date().toLocaleTimeString('de-DE');
  CLIENT_LOG.push('[' + ts + '] ' + line);
  if (CLIENT_LOG.length > 200) CLIENT_LOG.shift();
  const el = document.getElementById('log-client');
  if (el) el.textContent = CLIENT_LOG.join('\n');
}
function redactForLog(data) {
  if (Array.isArray(data)) return data.map(redactForLog);
  if (data && typeof data === 'object') {
    const out = {};
    for (const k of Object.keys(data)) out[k] = /pass|secret|token/i.test(k) ? '***' : redactForLog(data[k]);
    return out;
  }
  return data;
}
const QUIET = new Set(['live', 'service_status', 'api_log', 'scan_status']);
async function api(action, opts) {
  opts = opts || {};
  let url = API + '?action=' + encodeURIComponent(action);
  if (opts.query) url += '&' + opts.query;
  const init = { method: opts.method || 'GET' };
  if (opts.body) { init.body = JSON.stringify(opts.body); init.headers = {'Content-Type': 'application/json'}; }
  const quiet = QUIET.has(action);
  if (!quiet) clientLog('-> ' + init.method + ' action=' + action);
  let res, text;
  try { res = await fetch(url, init); text = await res.text(); }
  catch (e) { clientLog('<- ' + action + ': NETZWERKFEHLER ' + e.message); return { error: 'Netzwerkfehler: ' + e.message }; }
  try {
    const data = JSON.parse(text);
    if (!quiet) clientLog('<- ' + action + ': HTTP ' + res.status + ' ' + JSON.stringify(redactForLog(data)).slice(0, 200));
    return data;
  } catch (e) {
    clientLog('<- ' + action + ': HTTP ' + res.status + ', KEIN JSON: ' + text.slice(0, 150));
    return { error: 'Unerwartete Antwort vom Server (HTTP ' + res.status + ') - siehe Browser-Konsole (F12)' };
  }
}
function toast(msg, ok) {
  const t = document.getElementById('toast');
  t.textContent = msg;
  t.className = 'toast show ' + (ok ? 'ok' : 'err');
  setTimeout(() => t.className = 'toast', 3000);
}
function esc(s) {
  return String(s === undefined || s === null ? '' : s).replace(/[&<>"']/g, c => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
}
function num(v) {
  v = String(v === undefined || v === null ? '' : v).trim().replace(',', '.');
  if (v === '') return NaN;
  return Number(v); // versteht auch 0x34
}
function fmtTime(ts) { return ts ? new Date(ts * 1000).toLocaleString('de-DE') : '-'; }

document.querySelectorAll('.nav-item').forEach(item => {
  item.addEventListener('click', () => {
    document.querySelectorAll('.nav-item').forEach(i => i.classList.remove('active'));
    document.querySelectorAll('.page').forEach(p => p.classList.remove('active'));
    item.classList.add('active');
    document.getElementById('page-' + item.dataset.page).classList.add('active');
    const r = { ports: renderPorts, devices: renderDevices, diag: renderDiagPorts, loxone: renderLoxone }[item.dataset.page];
    if (r) r();
  });
});

function toggleSwitch(id) { setToggled(id, !isToggled(id)); applyLocalBrokerVisibility(); markDirty(); }
function isToggled(id) { const el = document.getElementById(id); return el && el.dataset.checked === 'true'; }
function setToggled(id, val) { const el = document.getElementById(id); if (el) el.dataset.checked = val ? 'true' : 'false'; }
function applyLocalBrokerVisibility() {
  const local = isToggled('use_local_broker');
  document.getElementById('local-broker-bar').style.display = local ? '' : 'none';
  document.getElementById('external-broker-fields').style.display = local ? 'none' : '';
  const tf = document.getElementById('tls-fields');
  if (tf) tf.style.display = isToggled('mqtt_tls') ? '' : 'none';
}

// ── Zustand ─────────────────────────────────────────────────────────────────
let CFG = null;     // Arbeitskopie (wird mit "Speichern" geschrieben)
let SAVED = null;   // zuletzt gespeicherter Stand (Diagnose, Loxone-Import)
let META = { templates: [], hw: {} };
let LIVE = null;

function markDirty() { document.getElementById('dirty').classList.add('show'); }
function clearDirty() { document.getElementById('dirty').classList.remove('show'); }

// Generischer Feld-Setter: data-k="ports.0.baud", data-t = str|int|float|intnull|bool
function getPath(obj, path) { return path.split('.').reduce((o, k) => o == null ? o : o[k], obj); }
function setPath(obj, path, val) {
  const keys = path.split('.');
  const last = keys.pop();
  const target = keys.reduce((o, k) => o[k], obj);
  target[last] = val;
}
function upd(el, rerender) {
  const t = el.dataset.t || 'str';
  let v = el.value;
  if (t === 'int') { v = num(v); if (isNaN(v)) v = 0; v = Math.trunc(v); }
  else if (t === 'float') { v = num(v); if (isNaN(v)) v = 0; }
  else if (t === 'intnull') { v = num(v); v = isNaN(v) ? null : Math.trunc(v); }
  else if (t === 'id') { v = v.trim().toLowerCase(); el.value = v; }
  setPath(CFG, el.dataset.k, v);
  markDirty();
  if (rerender) rerender();
}
function tog(el, rerender) {
  const v = el.dataset.checked !== 'true';
  el.dataset.checked = v ? 'true' : 'false';
  setPath(CFG, el.dataset.k, v);
  markDirty();
  if (rerender) rerender();
}
function opts(list, cur) {
  return list.map(o => {
    const [v, l] = Array.isArray(o) ? o : [o, o];
    return '<option value="' + esc(v) + '"' + (String(v) === String(cur) ? ' selected' : '') + '>' + esc(l) + '</option>';
  }).join('');
}

// ── Laden/Speichern ─────────────────────────────────────────────────────────
async function loadAll() {
  const c = await api('config');
  if (c.error) { toast(c.error, false); return; }
  CFG = c;
  CFG.ports = CFG.ports || [];
  CFG.devices = CFG.devices || [];
  SAVED = JSON.parse(JSON.stringify(CFG));
  const m = await api('meta');
  if (!m.error) META = m;
  fillMqtt();
  renderAll();
  clearDirty();
}
function renderAll() { renderPorts(); renderDevices(); renderDiagPorts(); renderLoxone(); renderOverview(); }

function fillMqtt() {
  const m = CFG.mqtt || {};
  setToggled('use_local_broker', m.use_local_broker !== false);
  document.getElementById('mqtt_host').value = m.host || '';
  document.getElementById('mqtt_port').value = m.port || 1883;
  document.getElementById('mqtt_username').value = m.username || '';
  document.getElementById('mqtt_password').value = '';
  document.getElementById('mqtt_password').placeholder = m.password_set ? 'gespeichert - leer lassen zum Beibehalten' : '';
  document.getElementById('topic_prefix').value = m.topic_prefix || 'miraibus/';
  document.getElementById('client_id').value = m.client_id || 'miraibus';
  document.getElementById('local-broker-info').textContent = 'MQTT-Broker (aus LoxBerry): ' + (CFG.local_broker_info || 'nicht konfiguriert');
  setToggled('mqtt_tls', !!m.tls);
  document.getElementById('mqtt_tls_port').value = m.tls_port || 8883;
  document.getElementById('mqtt_tls_servername').value = m.tls_servername || '';
  applyLocalBrokerVisibility();
  loadCaInfo();
}

// ── MQTT über TLS (wie abfallio/MiraiBridge: kein Terminal nötig) ───────────
async function loadCaInfo() {
  const r = await api('mqtt_ca_info');
  const el = document.getElementById('ca-info');
  document.getElementById('btn-ca-remove').style.display = r && r.info ? '' : 'none';
  if (!r || !r.info) { el.textContent = 'Kein Zertifikat hochgeladen (es gelten die öffentlichen Zertifizierungsstellen des Systems).'; return; }
  const i = r.info;
  el.innerHTML = '<strong>' + esc(i.subject) + '</strong>' +
    (i.is_ca ? ' (Zertifizierungsstelle)' : (i.self_signed ? ' (selbst ausgestellt)' : ', ausgestellt von ' + esc(i.issuer))) +
    '<br>gültig für: <span class="mono">' + esc((i.names || []).join(', ') || '-') + '</span>' +
    '<br>gültig bis: ' + esc(i.valid_to) + (i.expired ? ' <span class="badge err">abgelaufen</span>' : '') +
    (i.count > 1 ? '<br>' + i.count + ' Zertifikate in der Datei (Kette)' : '');
}
async function uploadCa(input) {
  const f = input.files && input.files[0];
  input.value = '';
  if (!f) return;
  if (f.size > 65536) { toast('Datei zu groß - das ist kein Zertifikat', false); return; }
  const fd = new FormData();
  fd.append('ca', f);
  fd.append('host', isToggled('use_local_broker') ? (CFG.local_broker_info || '').replace(/:\d+$/, '') : document.getElementById('mqtt_host').value.trim());
  clientLog('-> POST action=mqtt_ca_upload (' + f.name + ', ' + f.size + ' Bytes)');
  let r;
  try { r = await (await fetch(API + '?action=mqtt_ca_upload', { method: 'POST', body: fd })).json(); }
  catch (e) { r = { success: false, code: 'upload_failed' }; }
  clientLog('<- mqtt_ca_upload: ' + JSON.stringify(r).slice(0, 200));
  if (!r.success) {
    toast({ too_large: 'Datei zu groß', not_a_certificate: 'Die Datei enthält kein Zertifikat (.crt/.pem erwartet)' }[r.code] || 'Hochladen fehlgeschlagen', false);
    return;
  }
  toast('Zertifikat gespeichert - jetzt speichern und Verbindung testen', true);
  if (r.suggested_servername && !document.getElementById('mqtt_tls_servername').value) {
    document.getElementById('mqtt_tls_servername').value = r.suggested_servername;
    markDirty();
    toast('Zertifikat gespeichert. Es ist auf „' + r.suggested_servername + '“ ausgestellt - als Zertifikatsname eingetragen, bitte speichern.', true);
  }
  loadCaInfo();
}
async function removeCa() {
  if (!confirm('Hochgeladenes Zertifikat entfernen?')) return;
  const r = await api('mqtt_ca_remove', { method: 'POST', body: {} });
  toast(r.success ? 'Zertifikat entfernt - bitte speichern' : 'Fehler', !!r.success);
  loadCaInfo();
}
const MQTT_TEST_TEXT = {
  tls_untrusted: 'Das Zertifikat des Brokers ist nicht vertrauenswürdig. Das passende Broker- bzw. CA-Zertifikat hochladen.',
  tls_name: 'Das Zertifikat des Brokers ist auf einen anderen Namen ausgestellt als den eingetragenen Host.',
  tls_expired: 'Das Zertifikat des Brokers ist abgelaufen oder noch nicht gültig (auch die Uhrzeit des LoxBerry prüfen).',
  tls_on_plain_port: 'Unter diesem Port antwortet der Broker unverschlüsselt. TLS-Port prüfen (meist 8883).',
  plain_on_tls_port: 'Der Broker hat die Verbindung sofort beendet - vermutlich ist das ein TLS-Port. TLS einschalten.',
  auth: 'Der Broker hat Benutzername oder Passwort abgelehnt.',
  refused: 'Unter dieser Adresse und diesem Port nimmt niemand Verbindungen an (Port falsch oder Broker aus).',
  unreachable: 'Der Broker-Host ist nicht erreichbar (Name oder Adresse prüfen).',
  timeout: 'Keine Antwort vom Broker (Firewall, falscher Port?).',
  ca_file: 'Das hochgeladene Zertifikat ist nicht lesbar - bitte neu hochladen.',
  other: 'Verbindung fehlgeschlagen.',
};
async function testMqtt() {
  const el = document.getElementById('mqtt-test-result');
  el.innerHTML = '<div class="hint">Teste Verbindung ...</div>';
  const r = await api('mqtt_test');
  if (r.ok) {
    el.innerHTML = '<div class="status-bar"><span class="status-dot ok"></span><span>Verbindung OK: ' + esc(r.broker) + (r.tls ? ' (verschlüsselt)' : ' (unverschlüsselt)') + '</span></div>';
    return;
  }
  let html = '<div class="status-bar"><span class="status-dot err"></span><span>' + esc(MQTT_TEST_TEXT[r.kind] || MQTT_TEST_TEXT.other) + '</span></div>';
  if (r.suggested_servername) {
    html += '<div class="hint">Das Zertifikat ist auf <strong>' + esc(r.suggested_servername) + '</strong> ausgestellt. <span class="card-toggle" onclick="applyServername(\'' + esc(r.suggested_servername) + '\')">als Zertifikatsname übernehmen</span></div>';
  }
  html += '<div class="hint mono" style="font-size:11px">' + esc(r.broker || '') + ' - ' + esc(r.message || r.error || '') + '</div>';
  el.innerHTML = html;
}
function applyServername(n) {
  document.getElementById('mqtt_tls_servername').value = n;
  markDirty();
  toast('Übernommen - bitte speichern und erneut testen', true);
}
function readMqtt() {
  return {
    use_local_broker: isToggled('use_local_broker'),
    host: document.getElementById('mqtt_host').value.trim(),
    port: parseInt(document.getElementById('mqtt_port').value || '1883', 10),
    username: document.getElementById('mqtt_username').value,
    password: document.getElementById('mqtt_password').value,
    topic_prefix: document.getElementById('topic_prefix').value.trim() || 'miraibus/',
    client_id: document.getElementById('client_id').value.trim() || 'miraibus',
    tls: isToggled('mqtt_tls'),
    tls_port: parseInt(document.getElementById('mqtt_tls_port').value || '8883', 10),
    tls_servername: document.getElementById('mqtt_tls_servername').value.trim(),
  };
}

function showWarnings(list) {
  const box = document.getElementById('warnbox');
  if (!list || !list.length) { box.classList.remove('show'); return; }
  document.getElementById('warnlist').innerHTML = list.map(w => '<li>' + esc(w) + '</li>').join('');
  box.classList.add('show');
}
function hideWarnings() { showWarnings([]); }

async function saveConfig() {
  const body = { ports: CFG.ports, devices: CFG.devices, mqtt: readMqtt() };
  const r = await api('config', { method: 'POST', body });
  if (!r.ok) { toast(r.error || 'Fehler beim Speichern', false); return false; }
  const warn = (r.warnings || []).slice();
  if (r.validate_error) warn.unshift(r.validate_error);
  showWarnings(warn);
  toast('Gespeichert - Dienst wird neu gestartet' + (warn.length ? ' (' + warn.length + ' Hinweis(e))' : ''), true);
  await loadAll();
  setTimeout(pollLive, 2500);
  return true;
}

// ── Übersicht ───────────────────────────────────────────────────────────────
// hardware.json von MiraiBase: welche Schnittstellen es gibt und wem sie
// gehoeren. Fehlt sie, laeuft MiraiBus ohne Zuordnung (z.B. nur USB).
function hwInterfaces() { const h = META.hw && META.hw.hardware; return (h && h.interfaces) || []; }
function ifaceForDevice(dev) { return hwInterfaces().find(i => i.device && i.device === dev); }
function hwSummary() {
  const h = META.hw && META.hw.hardware;
  if (!h) return { ok: true, text: 'MiraiBase nicht installiert - Ports werden direkt hier eingerichtet (z.B. USB-Adapter)' };
  const mine = hwInterfaces().filter(i => i.owner === 'miraibus');
  return { ok: true, text: (h.profile && h.profile.label || 'Profil ?') + ' - ' + mine.length + ' Schnittstelle(n) an MiraiBus zugewiesen' };
}

function renderOverview() {
  if (!CFG) return;
  const hs = hwSummary();
  document.getElementById('dot-hw').className = 'status-dot ' + (hs.ok ? 'ok' : 'err');
  document.getElementById('txt-hw').textContent = hs.text;
  const link = document.getElementById('mb-link');
  if (META.hw && META.hw.miraibase_url) { link.href = META.hw.miraibase_url; link.style.display = ''; } else link.style.display = 'none';

  const live = LIVE && !LIVE.error ? LIVE : null;
  document.getElementById('dot-mqtt').className = 'status-dot ' + (live && live.mqtt_connected ? 'ok' : 'err');
  document.getElementById('txt-mqtt').textContent = live ? ('MQTT: ' + (live.mqtt_connected ? 'verbunden' : 'nicht verbunden')) : ('MQTT: ' + ((LIVE && LIVE.error) || 'unbekannt'));

  const lp = live ? live.ports : [];
  document.getElementById('ov-ports').innerHTML = !CFG.ports.length ? '<div class="hint">Noch kein Port eingerichtet - Seite "Ports".</div>' :
    '<table class="ga-table"><thead><tr><th>Port</th><th>Schnittstelle</th><th>Zustand</th><th>Anfragen</th><th>Fehler</th></tr></thead><tbody>' +
    CFG.ports.map(p => {
      const s = lp.find(x => x.id === p.id);
      const state = !p.enabled ? '<span class="badge">deaktiviert</span>' : !s ? '<span class="badge">-</span>' :
        '<span class="badge ' + (s.state === 'ok' ? 'ok' : 'err') + '" title="' + esc(s.error || '') + '">' + esc(s.state) + '</span>';
      return '<tr><td>' + esc(p.label || p.id) + '</td><td class="mono">' + esc(p.device) + '</td><td>' + state + '</td><td class="mono">' + (s ? s.requests : '') + '</td><td class="mono">' + (s ? s.errors : '') + '</td></tr>';
    }).join('') + '</tbody></table>';

  const ld = live ? live.devices : [];
  document.getElementById('ov-devices').innerHTML = !CFG.devices.length ? '<div class="hint">Noch kein Gerät angelegt - Seite "Geräte".</div>' :
    '<table class="ga-table"><thead><tr><th>Gerät</th><th>Port</th><th>Adresse</th><th>Zustand</th><th>Letzte Abfrage</th><th>Letzter Fehler</th></tr></thead><tbody>' +
    CFG.devices.map(d => {
      const s = ld.find(x => x.id === d.id);
      const state = !d.enabled ? '<span class="badge">deaktiviert</span>' : !s ? '<span class="badge">-</span>' :
        '<span class="badge ' + (s.online ? 'ok' : 'err') + '">' + (s.online ? 'online' : (s.last_poll ? 'offline' : 'wartet')) + '</span>';
      return '<tr><td>' + esc(d.name || d.id) + '</td><td>' + esc(d.port) + '</td><td class="mono">' + esc(d.slave_id) + '</td><td>' + state +
        '</td><td class="mono">' + (s ? fmtTime(s.last_poll) : '') + '</td><td style="font-size:12px">' + esc(s ? s.last_error : '') + '</td></tr>';
    }).join('') + '</tbody></table>';
}

async function reloadHw() {
  const m = await api('meta');
  if (!m.error) { META = m; renderPorts(); renderOverview(); }
}

// ── Ports ───────────────────────────────────────────────────────────────────
const BAUDS = [1200, 2400, 4800, 9600, 19200, 38400, 57600, 115200];
function newPort(id, label, device) {
  return { id, label, device, enabled: true, baud: 9600, parity: 'N', data_bits: 8, stop_bits: 1, timeout_ms: 500, inter_request_delay_ms: 20 };
}
function nextId(prefix, list) {
  for (let n = 1; ; n++) { const id = prefix + n; if (!list.some(x => x.id === id)) return id; }
}
function adoptMiraiBasePorts() {
  const ifs = hwInterfaces().filter(i => i.type === 'rs485' && i.device && i.owner === 'miraibus');
  if (!META.hw || !META.hw.hardware) { toast('MiraiBase ist nicht installiert - Ports bitte manuell bzw. als USB-Adapter anlegen', false); return; }
  const add = ifs.filter(it => !CFG.ports.some(p => p.id === it.id || p.device === it.device));
  add.forEach(it => CFG.ports.push(newPort(it.id, it.label || it.id, it.device)));
  if (!ifs.length) toast('In MiraiBase ist MiraiBus keine RS485-Schnittstelle zugewiesen (Seite "Funktionen")', false);
  else toast(add.length ? add.length + ' Port(s) übernommen - Speichern nicht vergessen' : 'Alle zugewiesenen Schnittstellen sind schon angelegt', true);
  if (add.length) markDirty();
  renderPorts(); renderDevices(); renderOverview();
}
function addUsbPort() {
  const path = document.getElementById('add-usb').value;
  if (!path) { toast('Kein (freier) USB-Adapter erkannt', false); return; }
  const name = path.replace(/^.*\//, '').replace(/^usb-/, '').replace(/-if\d+.*$/, '');
  CFG.ports.push(newPort(nextId('usb-', CFG.ports), 'USB ' + name, path));
  markDirty(); renderPorts(); renderDevices();
}
function addManualPort() {
  CFG.ports.push(newPort(nextId('port-', CFG.ports), 'Serieller Port', ''));
  markDirty(); renderPorts(); renderDevices();
}
function removePort(i) {
  const p = CFG.ports[i];
  const used = CFG.devices.filter(d => d.port === p.id);
  if (used.length && !confirm('An Port "' + p.id + '" hängen ' + used.length + ' Gerät(e). Trotzdem entfernen? (Die Geräte bleiben erhalten, werden aber nicht mehr abgefragt.)')) return;
  CFG.ports.splice(i, 1);
  markDirty(); renderPorts(); renderDevices(); renderOverview();
}

function renderPorts() {
  if (!CFG) return;
  const det = (META.hw && META.hw.detected) || {};
  const all = [...(det.tty || []).map(t => t.path), ...(det.by_id || []).map(t => t.path)];
  document.getElementById('dl-devices').innerHTML = all.map(p => '<option value="' + esc(p) + '">').join('');
  const freeUsb = (det.by_id || []).filter(t => !CFG.ports.some(p => p.device === t.path));
  document.getElementById('add-usb').innerHTML = freeUsb.length ? opts(freeUsb.map(t => [t.path, t.path.replace(/^.*\//, '')]), '') : '<option value="">kein freier USB-Adapter erkannt</option>';

  const el = document.getElementById('ports-list');
  const mbHint = document.getElementById('ports-mb-hint');
  const h = META.hw && META.hw.hardware;
  mbHint.innerHTML = h ? ('Hardware laut MiraiBase: <strong>' + esc(h.profile && h.profile.label) + '</strong>.' + (META.hw.miraibase_url ? ' Schnittstellen zuweisen: <a href="' + esc(META.hw.miraibase_url) + '">MiraiBase → Funktionen</a>.' : ''))
    : 'MiraiBase ist nicht installiert - für USB-Adapter nicht nötig. Für den Waveshare-HAT oder das Mirai-Baseboard MiraiBase installieren (richtet config.txt und Zuordnung ein).';
  if (!CFG.ports.length) { el.innerHTML = '<div class="card"><div class="hint">Noch kein Port. Mit MiraiBase: oben "Schnittstellen aus MiraiBase übernehmen"; mit USB-Adapter: "USB-Adapter hinzufügen".</div></div>'; return; }
  el.innerHTML = CFG.ports.map((p, i) => {
    const k = 'ports.' + i + '.';
    const present = all.includes(p.device);
    const it = ifaceForDevice(p.device);
    const foreign = it && it.owner && it.owner !== 'miraibus';
    return '<div class="card">' +
      '<div class="dev-head"><div class="toggle" data-k="' + k + 'enabled" data-checked="' + !!p.enabled + '" onclick="tog(this)"></div>' +
      '<div class="card-title">' + esc(p.label || p.id) + ' <span class="badge mono">' + esc(p.id) + '</span></div>' +
      (p.device && !present ? '<span class="badge err" title="Diese Schnittstelle ist im System gerade nicht vorhanden">nicht vorhanden</span>' : '') +
      (foreign ? '<span class="badge err" title="In MiraiBase einem anderen Plugin zugewiesen - MiraiBus öffnet sie nicht">gehört ' + esc(it.owner) + '</span>' : '') +
      '<button class="btn btn-secondary btn-sm" onclick="removePort(' + i + ')">Entfernen</button></div>' +
      '<div class="row">' +
        '<div class="field"><label>Bezeichnung</label><input type="text" data-role="none" data-k="' + k + 'label" value="' + esc(p.label) + '" onchange="upd(this)"></div>' +
        '<div class="field" style="flex:2"><label>Schnittstelle</label><input type="text" class="mono" data-role="none" list="dl-devices" data-k="' + k + 'device" value="' + esc(p.device) + '" onchange="upd(this, renderPorts)" placeholder="/dev/ttySC0"></div>' +
      '</div><div class="row">' +
        '<div class="field"><label>Baudrate</label><select data-role="none" data-t="int" data-k="' + k + 'baud" onchange="upd(this)">' + opts(BAUDS, p.baud) + '</select></div>' +
        '<div class="field"><label>Parität</label><select data-role="none" data-k="' + k + 'parity" onchange="upd(this)">' + opts([['N','keine (N)'],['E','gerade (E)'],['O','ungerade (O)']], p.parity) + '</select></div>' +
        '<div class="field"><label>Datenbits</label><select data-role="none" data-t="int" data-k="' + k + 'data_bits" onchange="upd(this)">' + opts([8, 7], p.data_bits) + '</select></div>' +
        '<div class="field"><label>Stoppbits</label><select data-role="none" data-t="int" data-k="' + k + 'stop_bits" onchange="upd(this)">' + opts([1, 2], p.stop_bits) + '</select></div>' +
        '<div class="field"><label>Timeout (ms)</label><input type="number" data-role="none" data-t="int" data-k="' + k + 'timeout_ms" value="' + esc(p.timeout_ms) + '" onchange="upd(this)"></div>' +
        '<div class="field"><label>Pause zw. Anfragen (ms)</label><input type="number" data-role="none" data-t="int" data-k="' + k + 'inter_request_delay_ms" value="' + esc(p.inter_request_delay_ms) + '" onchange="upd(this)"></div>' +
      '</div></div>';
  }).join('');
}

// ── Geräte ──────────────────────────────────────────────────────────────────
const TABLES = [['input', 'Input (FC04)'], ['holding', 'Holding (FC03)'], ['coil', 'Coil (FC01)'], ['discrete', 'Diskret (FC02)']];
const TYPES = ['uint16', 'int16', 'uint32', 'int32', 'float32', 'uint64', 'int64', 'float64'];
const ORDERS = [['abcd', 'ABCD (Standard)'], ['cdab', 'CDAB (Wort getauscht)'], ['badc', 'BADC'], ['dcba', 'DCBA']];
function isBit(t) { return t === 'coil' || t === 'discrete'; }

function tplById(id) { return (META.templates || []).find(t => t.id === id); }
function renderTplHint() {
  const t = tplById(document.getElementById('add-tpl').value);
  if (!t) { document.getElementById('tpl-hint').textContent = ''; return; }
  const s = t.serial ? (' Erwartete Schnittstelle: ' + t.serial.baud + ' Baud, 8' + t.serial.parity + t.serial.stop_bits + '.') : '';
  document.getElementById('tpl-hint').textContent = (t.description || '') + s + (t.verified === false && t.note ? ' ⚠ ' + t.note : '');
}

function addDevice() {
  const t = tplById(document.getElementById('add-tpl').value);
  const port = document.getElementById('add-port').value;
  if (!t) return;
  if (!port) { toast('Zuerst einen Port anlegen (Seite "Ports")', false); return; }
  const base = t.id === 'generic' ? 'geraet' : t.id.replace(/^[a-z]+_/, '');
  let id = base, n = 2;
  while (CFG.devices.some(d => d.id === id)) id = base + '_' + (n++);
  CFG.devices.push({
    id, name: t.label.replace(/\s*\(.*\)$/, ''), port, slave_id: 1, enabled: true,
    poll_interval_seconds: t.poll_interval_seconds || 10, template: t.id,
    max_gap: t.max_gap || 0, max_block: t.max_block || 0,
    registers: (t.registers || []).map(r => Object.assign({ unit: '', word_order: 'abcd', scale: 1, offset: 0, decimals: null, writable: false }, JSON.parse(JSON.stringify(r)))),
  });
  const p = CFG.ports.find(x => x.id === port);
  if (t.serial && p && (p.baud !== t.serial.baud || p.parity !== t.serial.parity)) {
    toast('Hinweis: Vorlage erwartet ' + t.serial.baud + ' Baud/' + t.serial.parity + ', Port steht auf ' + p.baud + '/' + p.parity, false);
  }
  markDirty(); renderDevices();
}
function removeDevice(i) {
  if (!confirm('Gerät "' + (CFG.devices[i].name || CFG.devices[i].id) + '" entfernen?')) return;
  CFG.devices.splice(i, 1); markDirty(); renderDevices(); renderOverview();
}
function addRegister(i) {
  const d = CFG.devices[i];
  const last = d.registers[d.registers.length - 1];
  d.registers.push({ name: 'wert' + (d.registers.length + 1), label: '', unit: '', table: last ? last.table : 'holding', address: 0, type: last && !isBit(last.table) ? last.type : (last ? 'bool' : 'uint16'), word_order: last ? last.word_order : 'abcd', scale: 1, offset: 0, decimals: null, writable: false });
  markDirty(); renderDevices();
}
function removeRegister(i, j) { CFG.devices[i].registers.splice(j, 1); markDirty(); renderDevices(); }
function onTableChange(el) {
  upd(el);
  const [, i, , j] = el.dataset.k.split('.');
  const r = CFG.devices[i].registers[j];
  if (isBit(r.table)) { r.type = 'bool'; if (r.table === 'discrete') r.writable = false; }
  else { if (r.type === 'bool') r.type = 'uint16'; if (r.table === 'input') r.writable = false; }
  renderDevices();
}

function regRow(d, r, i, j) {
  const k = 'devices.' + i + '.registers.' + j + '.';
  const bit = isBit(r.table);
  const canWrite = r.table === 'holding' || r.table === 'coil';
  return '<tr>' +
    '<td><input type="text" class="mono" style="width:130px" data-role="none" data-t="id" data-k="' + k + 'name" value="' + esc(r.name) + '" onchange="upd(this)"></td>' +
    '<td><input type="text" style="width:150px" data-role="none" data-k="' + k + 'label" value="' + esc(r.label) + '" onchange="upd(this)"></td>' +
    '<td><select data-role="none" data-k="' + k + 'table" onchange="onTableChange(this)">' + opts(TABLES, r.table) + '</select></td>' +
    '<td><input type="text" class="mono" style="width:70px" data-role="none" data-t="int" data-k="' + k + 'address" value="' + esc(r.address) + '" onchange="upd(this)" title="dezimal oder 0x.."></td>' +
    '<td>' + (bit ? '<span class="hint">bool</span>' : '<select data-role="none" data-k="' + k + 'type" onchange="upd(this)">' + opts(TYPES, r.type) + '</select>') + '</td>' +
    '<td>' + (bit ? '' : '<select data-role="none" data-k="' + k + 'word_order" onchange="upd(this)">' + opts(ORDERS, r.word_order || 'abcd') + '</select>') + '</td>' +
    '<td>' + (bit ? '' : '<input type="text" class="mono" style="width:70px" data-role="none" data-t="float" data-k="' + k + 'scale" value="' + esc(r.scale === undefined ? 1 : r.scale) + '" onchange="upd(this)" title="Anzeigewert = Rohwert × Faktor + Offset">') + '</td>' +
    '<td><input type="text" style="width:55px" data-role="none" data-k="' + k + 'unit" value="' + esc(r.unit) + '" onchange="upd(this)"></td>' +
    '<td>' + (bit ? '' : '<input type="text" class="mono" style="width:45px" data-role="none" data-t="intnull" data-k="' + k + 'decimals" value="' + esc(r.decimals === null || r.decimals === undefined ? '' : r.decimals) + '" onchange="upd(this)" title="leer = automatisch">') + '</td>' +
    '<td>' + (canWrite ? '<div class="toggle toggle-danger" data-k="' + k + 'writable" data-checked="' + !!r.writable + '" onclick="tog(this)" title="per MQTT .../set/' + esc(r.name) + ' schreibbar"></div>' : '') + '</td>' +
    '<td class="lv mono" id="lv-' + esc(d.id) + '-' + esc(r.name) + '">-</td>' +
    '<td><button class="btn btn-secondary btn-sm" onclick="removeRegister(' + i + ',' + j + ')" title="Register entfernen">✕</button></td>' +
  '</tr>';
}

function renderDevices() {
  if (!CFG) return;
  document.getElementById('add-tpl').innerHTML = opts((META.templates || []).map(t => [t.id, t.label]), document.getElementById('add-tpl').value || 'generic');
  const portOpts = CFG.ports.map(p => [p.id, (p.label || p.id) + ' (' + p.id + ')']);
  document.getElementById('add-port').innerHTML = portOpts.length ? opts(portOpts, document.getElementById('add-port').value) : '<option value="">- erst einen Port anlegen -</option>';
  renderTplHint();

  const el = document.getElementById('devices-list');
  if (!CFG.devices.length) { el.innerHTML = ''; return; }
  el.innerHTML = CFG.devices.map((d, i) => {
    const k = 'devices.' + i + '.';
    const tpl = tplById(d.template);
    const portKnown = CFG.ports.some(p => p.id === d.port);
    return '<div class="card">' +
      '<div class="dev-head"><div class="toggle" data-k="' + k + 'enabled" data-checked="' + !!d.enabled + '" onclick="tog(this)"></div>' +
      '<div class="card-title">' + esc(d.name || d.id) + '</div><span class="badge" id="ob-' + esc(d.id) + '">-</span>' +
      '<button class="btn btn-secondary btn-sm" onclick="removeDevice(' + i + ')">Entfernen</button></div>' +
      (tpl && tpl.verified === false && tpl.note ? '<div class="hint warn" style="margin-bottom:10px">Vorlage "' + esc(tpl.label) + '": ' + esc(tpl.note) + '</div>' : '') +
      '<div class="row">' +
        '<div class="field"><label>Name</label><input type="text" data-role="none" data-k="' + k + 'name" value="' + esc(d.name) + '" onchange="upd(this)"></div>' +
        '<div class="field"><label>ID (im Topic, a-z 0-9 _ -)</label><input type="text" class="mono" data-role="none" data-t="id" data-k="' + k + 'id" value="' + esc(d.id) + '" onchange="upd(this, renderDevices)"></div>' +
        '<div class="field"><label>Port</label><select data-role="none" data-k="' + k + 'port" onchange="upd(this)">' + opts(portOpts.concat(portKnown ? [] : [[d.port, d.port + ' (fehlt!)']]), d.port) + '</select></div>' +
      '</div><div class="row">' +
        '<div class="field"><label>Modbus-Adresse</label><input type="number" data-role="none" data-t="int" min="1" max="247" data-k="' + k + 'slave_id" value="' + esc(d.slave_id) + '" onchange="upd(this)"></div>' +
        '<div class="field"><label>Abfrage alle (s)</label><input type="number" data-role="none" data-t="int" min="1" data-k="' + k + 'poll_interval_seconds" value="' + esc(d.poll_interval_seconds) + '" onchange="upd(this)"></div>' +
        '<div class="field"><label>Lücke mitlesen (Register)</label><input type="number" data-role="none" data-t="int" min="0" data-k="' + k + 'max_gap" value="' + esc(d.max_gap || 0) + '" onchange="upd(this)" title="0 = nur direkt angrenzende Register gemeinsam lesen (sicher für empfindliche Geräte)"></div>' +
        '<div class="field"><label>Max. Register/Anfrage</label><input type="number" data-role="none" data-t="int" min="0" data-k="' + k + 'max_block" value="' + esc(d.max_block || 0) + '" onchange="upd(this)" title="0 = Protokollgrenze (125)"></div>' +
      '</div>' +
      '<div style="overflow-x:auto"><table class="ga-table reg-table"><thead><tr><th>Name (Topic)</th><th>Bezeichnung</th><th>Typ</th><th>Adresse</th><th>Datentyp</th><th>Wortfolge</th><th>Faktor</th><th>Einheit</th><th>Nachk.</th><th>Schreibbar</th><th>Live</th><th></th></tr></thead><tbody>' +
      d.registers.map((r, j) => regRow(d, r, i, j)).join('') +
      '</tbody></table></div>' +
      '<div class="btn-group" style="margin-bottom:0"><button class="btn btn-secondary btn-sm" onclick="addRegister(' + i + ')">+ Register</button></div>' +
    '</div>';
  }).join('');
  renderLiveValues();
}

function renderLiveValues() {
  if (!LIVE || LIVE.error) return;
  (LIVE.devices || []).forEach(d => {
    const b = document.getElementById('ob-' + d.id);
    if (b) { b.textContent = d.online ? 'online' : (d.last_poll ? 'offline' : 'wartet'); b.className = 'badge ' + (d.online ? 'ok' : 'err'); b.title = d.last_error || ''; }
    Object.entries(d.values || {}).forEach(([name, v]) => {
      const el = document.getElementById('lv-' + d.id + '-' + name);
      if (!el) return;
      if (v.error) { el.textContent = 'Fehler'; el.title = v.error; el.className = 'lv mono err'; }
      else { el.textContent = v.value === '' ? '-' : v.value + (v.unit ? ' ' + v.unit : ''); el.title = v.ts ? fmtTime(v.ts) : ''; el.className = 'lv mono'; }
    });
  });
}

// ── Diagnose ────────────────────────────────────────────────────────────────
function renderDiagPorts() {
  if (!SAVED) return;
  const ports = (SAVED.ports || []).filter(p => p.enabled);
  document.querySelectorAll('.diag-port').forEach(sel => {
    const cur = sel.value;
    sel.innerHTML = ports.length ? opts(ports.map(p => [p.id, (p.label || p.id) + ' (' + p.device + ')']), cur) : '<option value="">- kein aktiver, gespeicherter Port -</option>';
  });
}
function intField(id) { const v = num(document.getElementById(id).value); return isNaN(v) ? NaN : Math.trunc(v); }

function interpretRegisters(regs) {
  const buf = new DataView(new ArrayBuffer(8));
  const f32 = (hi, lo) => { buf.setUint16(0, hi); buf.setUint16(2, lo); return buf.getFloat32(0); };
  const u32 = (hi, lo) => (hi * 65536 + lo);
  const i32 = (hi, lo) => { buf.setUint16(0, hi); buf.setUint16(2, lo); return buf.getInt32(0); };
  const fmtF = v => (!isFinite(v) ? String(v) : (Math.abs(v) > 1e9 || (Math.abs(v) < 1e-4 && v !== 0)) ? v.toExponential(4) : parseFloat(v.toPrecision(7)).toString());
  return regs.map((r, i) => {
    const next = regs[i + 1];
    const pair = next !== undefined;
    return {
      hex: '0x' + r.toString(16).padStart(4, '0'), u16: r, i16: r > 32767 ? r - 65536 : r,
      f32: pair ? fmtF(f32(r, next)) : '', f32s: pair ? fmtF(f32(next, r)) : '',
      u32: pair ? u32(r, next) : '', u32s: pair ? u32(next, r) : '', i32: pair ? i32(r, next) : '',
    };
  });
}

async function diagRead() {
  const body = { port: document.getElementById('d-port').value, slave: intField('d-slave'), table: document.getElementById('d-table').value, address: intField('d-addr'), count: intField('d-count') };
  if (!body.port) { toast('Kein aktiver Port', false); return; }
  if ([body.slave, body.address, body.count].some(isNaN)) { toast('Bitte Zahlen eingeben', false); return; }
  const st = document.getElementById('d-status');
  st.textContent = 'lese ...';
  const r = await api('diag_read', { method: 'POST', body });
  const out = document.getElementById('d-result');
  if (!r.ok) { st.textContent = r.error || 'Fehler'; out.innerHTML = ''; return; }
  st.textContent = 'OK' + (r.result.raw_hex ? ' - Rohdaten: ' + r.result.raw_hex : '');
  if (r.result.bits) {
    out.innerHTML = '<table class="ga-table" style="margin-top:10px"><thead><tr><th>Adresse</th><th>Wert</th></tr></thead><tbody>' +
      r.result.bits.map((b, i) => '<tr><td class="mono">' + (body.address + i) + '</td><td class="mono">' + (b ? '1' : '0') + '</td></tr>').join('') + '</tbody></table>';
    return;
  }
  const rows = interpretRegisters(r.result.registers || []);
  out.innerHTML = '<div class="hint" style="margin-top:10px">Ab jeder Zeile gelesen: 16-Bit-Werte und - zusammen mit der nächsten Zeile - die 32-Bit-Deutungen. Der plausible Wert zeigt Datentyp und Wortfolge.</div>' +
    '<div style="overflow-x:auto"><table class="ga-table"><thead><tr><th>Adresse</th><th>Hex</th><th>uint16</th><th>int16</th><th>float32 ABCD</th><th>float32 CDAB</th><th>uint32 ABCD</th><th>uint32 CDAB</th><th>int32 ABCD</th></tr></thead><tbody>' +
    rows.map((x, i) => '<tr><td class="mono">' + (body.address + i) + ' <span class="hint">(0x' + (body.address + i).toString(16) + ')</span></td><td class="mono">' + x.hex + '</td><td class="mono">' + x.u16 + '</td><td class="mono">' + x.i16 +
      '</td><td class="mono">' + x.f32 + '</td><td class="mono">' + x.f32s + '</td><td class="mono">' + x.u32 + '</td><td class="mono">' + x.u32s + '</td><td class="mono">' + x.i32 + '</td></tr>').join('') +
    '</tbody></table></div>';
}

async function diagWrite() {
  const table = document.getElementById('w-table').value;
  const raw = document.getElementById('w-values').value.split(/[\s,;]+/).filter(Boolean);
  const body = { port: document.getElementById('w-port').value, slave: intField('w-slave'), table, address: intField('w-addr') };
  if (!body.port || !raw.length || isNaN(body.slave) || isNaN(body.address)) { toast('Port, Adressen und Werte angeben', false); return; }
  if (table === 'coil') {
    body.bits = raw.map(v => /^(1|true|on|ein)$/i.test(v));
  } else {
    body.values = raw.map(v => { const n = Math.trunc(num(v)); return isNaN(n) ? NaN : (n < 0 ? n + 65536 : n); });
    if (body.values.some(v => isNaN(v) || v < 0 || v > 65535)) { toast('Rohwerte müssen zwischen -32768 und 65535 liegen', false); return; }
  }
  const vals = table === 'coil' ? body.bits.map(b => b ? 1 : 0) : body.values;
  if (!confirm('Wirklich schreiben?\n\nGerät ' + body.slave + ', ' + table + ' ab Adresse ' + body.address + ':\n' + vals.join(', '))) return;
  const r = await api('diag_write', { method: 'POST', body });
  document.getElementById('w-status').textContent = r.ok ? 'geschrieben' : (r.error || 'Fehler');
  toast(r.ok ? 'Geschrieben' : (r.error || 'Fehler'), !!r.ok);
}

let SCAN_TIMER = null;
async function scanStart() {
  const body = { port: document.getElementById('s-port').value, from: intField('s-from'), to: intField('s-to'), table: document.getElementById('s-table').value, address: intField('s-addr'), count: 1 };
  if (!body.port) { toast('Kein aktiver Port', false); return; }
  const r = await api('scan_start', { method: 'POST', body });
  if (!r.ok) { document.getElementById('s-status').textContent = r.error || 'Fehler'; return; }
  pollScan(body.port);
}
async function pollScan(port) {
  clearTimeout(SCAN_TIMER);
  const r = await api('scan_status', { query: 'port=' + encodeURIComponent(port) });
  if (!r.ok) { document.getElementById('s-status').textContent = r.error || 'Fehler'; return; }
  const s = r.scan;
  const total = s.to - s.from + 1, done = Math.min(s.current - s.from, total);
  document.getElementById('s-status').textContent = s.running ? ('läuft ... ' + done + ' / ' + total + ' (Adresse ' + s.current + ')') : (s.started ? 'fertig - ' + s.found.length + ' Gerät(e) gefunden' : '');
  document.getElementById('s-result').innerHTML = !s.found.length ? '' :
    '<table class="ga-table" style="margin-top:10px"><thead><tr><th>Modbus-Adresse</th><th>Antwort</th></tr></thead><tbody>' +
    s.found.map(h => '<tr><td class="mono">' + h.slave + '</td><td>' + (h.note ? esc(h.note) : 'Wert ' + esc((h.registers || []).join(', '))) + '</td></tr>').join('') + '</tbody></table>';
  if (s.running) SCAN_TIMER = setTimeout(() => pollScan(port), 1000);
}

// ── Loxone-Import (aus dem GESPEICHERTEN Stand) ─────────────────────────────
function httpName(topic) { return topic.replace(/[\/ %]/g, '_'); }
function roCell(value, title) {
  const v = esc(value || '');
  const t = title ? ' title="' + esc(title) + '"' : '';
  return '<td><input type="text" class="mono" readonly data-role="none" value="' + v + '"' + t + ' onclick="this.select()"></td>';
}
function renderLoxone() {
  if (!SAVED) return;
  const prefix = (SAVED.mqtt && SAVED.mqtt.topic_prefix) || 'miraibus/';
  document.getElementById('lx-sub').textContent = prefix + '#';
  const devs = (SAVED.devices || []).filter(d => d.enabled);
  const sel = document.getElementById('loxone-device');
  const cur = sel.value;
  sel.innerHTML = opts([['', 'Alle Geräte']].concat(devs.map(d => [d.id, d.name || d.id])), cur);
  const chosen = devs.filter(d => !sel.value || d.id === sel.value);

  const rows = [], cmds = [];
  chosen.forEach(d => {
    const base = prefix + 'device/' + d.id + '/';
    (d.registers || []).forEach(r => {
      const desc = (r.label || r.name) + (r.unit ? ' (' + r.unit + ')' : '');
      rows.push({ label: (d.name || d.id) + ' - ' + desc, topic: base + 'state/' + r.name, desc });
      if (r.writable) {
        const t = base + 'set/' + r.name;
        if (isBit(r.table)) cmds.push({ label: (d.name || d.id) + ' - ' + desc + ' schalten', on: 'publish ' + t + ' 1', off: 'publish ' + t + ' 0', desc: 'Digitaler Virtueller Ausgang Befehl' });
        else cmds.push({ label: (d.name || d.id) + ' - ' + desc + ' setzen', on: 'publish ' + t + ' <v>', off: '', desc: 'Analoger Virtueller Ausgang Befehl (Wert in Anzeige-Einheit, Faktor wird umgerechnet)' });
      }
    });
    rows.push({ label: (d.name || d.id) + ' - erreichbar (1/0)', topic: base + 'online', desc: 'online' });
    rows.push({ label: (d.name || d.id) + ' - letzte erfolgreiche Abfrage (Unix-Zeit)', topic: base + 'last_poll', desc: 'last_poll' });
  });

  const thead = document.getElementById('loxone-state-thead');
  const tbody = document.getElementById('loxone-state-tbody');
  if (!rows.length) { thead.innerHTML = ''; tbody.innerHTML = '<tr><td class="hint">Noch kein (aktives, gespeichertes) Gerät.</td></tr>'; }
  else if (document.getElementById('loxone-protocol').value === 'udp') {
    thead.innerHTML = '<th>Bezeichnung</th><th>Befehlserkennung</th>';
    tbody.innerHTML = rows.map(r => '<tr>' + roCell(r.label, r.desc) + roCell('MQTT:\\i' + r.topic + '=\\i\\v') + '</tr>').join('');
  } else {
    thead.innerHTML = '<th>Bezeichnung (= Virtueller Eingang Name)</th>';
    tbody.innerHTML = rows.map(r => '<tr>' + roCell(httpName(r.topic), r.label) + '</tr>').join('');
  }
  document.getElementById('loxone-cmd-tbody').innerHTML = cmds.length ?
    cmds.map(c => '<tr>' + roCell(c.label, c.desc) + roCell(c.on) + roCell(c.off) + '</tr>').join('') :
    '<tr><td colspan="3" class="hint">Kein Register als schreibbar markiert.</td></tr>';
}

// ── Status ──────────────────────────────────────────────────────────────────
function toggleLog(name) {
  const pre = document.getElementById('log-' + name);
  const btn = document.getElementById('toggle-' + name);
  const show = pre.classList.toggle('log-hidden') === false;
  btn.textContent = show ? 'Log verbergen ^' : 'Log anzeigen v';
}
function applyServiceStatus(s) {
  const ok = !!s.running;
  document.querySelectorAll('#dot-svc, #dot-svc2').forEach(el => el.className = 'status-dot ' + (ok ? 'ok' : 'err'));
  const txt = (ok ? 'aktiv' : 'inaktiv') + (s.pid ? ' (PID ' + s.pid + ')' : '');
  document.getElementById('txt-svc').textContent = 'miraibus: ' + txt;
  document.getElementById('txt-svc2').textContent = txt;
  if (s.log !== undefined) document.getElementById('log-svc').textContent = s.log;
}
async function restartService() {
  const r = await api('service_restart', { method: 'POST' });
  toast(r.ok ? 'Dienst neu gestartet' : 'Fehler beim Neustart', !!r.ok);
}
async function pollStatus() {
  const s = await api('service_status');
  if (!s.error) applyServiceStatus(s);
  const l = await api('api_log');
  if (l.log !== undefined) document.getElementById('log-api').textContent = l.log;
}
async function pollLive() {
  LIVE = await api('live');
  renderOverview();
  renderLiveValues();
}

async function step(name, fn) {
  try { await fn(); }
  catch (e) { console.error('init-Schritt "' + name + '" fehlgeschlagen:', e); toast('Fehler beim Laden (' + name + '): ' + e.message, false); }
}

(async function init() {
  document.getElementById('ui-build').textContent = UI_BUILD;
  await step('config', loadAll);
  await step('status', pollStatus);
  await step('live', pollLive);
  setInterval(pollStatus, 5000);
  setInterval(pollLive, 5000);
})();
</script>
HTML

LoxBerry::Web::lbfooter();
