#!/bin/bash
# postroot.sh wird bei Installation/Update mit Root-Rechten ausgefuehrt.
# Parameter (LoxBerry sbin/plugininstall.pl, identisch zu froniusmqtt/
# EaseeMQTT, dort real-hardware-verifiziert):
#   $1=tempfile $2=pname $3=pfolder $4=pversion $5=lbhomedir $6=tempfolder
# Pfade NICHT fest verdrahten, sondern LoxBerrys REPLACELBP*-Platzhalter
# nutzen (Name/Folder-Kollisionsschutz, siehe froniusmqtt/postroot.sh).

PSCRIPTFOLDER=$(dirname "$0")

BINDIR="REPLACELBPBINDIR"
CFGDIR="REPLACELBPCONFIGDIR"
LOGDIR="REPLACELBPLOGDIR"
SYSTEMDUNIT="/etc/systemd/system/miraibus.service"
# Uebergabedatei von MiraiBase (Hardware-Plattform-Plugin), siehe README -
# fehlt sie, laeuft MiraiBus ohne Zuordnung (z.B. nur USB-Adapter).
LBHOMEDIR_REAL="${5:-/opt/loxberry}"
HARDWAREJSON="$LBHOMEDIR_REAL/config/plugins/miraibase/hardware.json"

mkdir -p "$BINDIR" "$CFGDIR" "$LOGDIR"
chown loxberry.loxberry "$LOGDIR" 2>/dev/null || true

# ── Go-Toolchain sicherstellen (gleiches Muster wie froniusmqtt) ───────────
NEED_GO_INSTALL=1
if command -v go &>/dev/null; then
  GO_VER="$(go version | grep -oE 'go[0-9]+\.[0-9]+' | head -1 | sed 's/go//')"
  GO_MAJOR="${GO_VER%%.*}"
  GO_MINOR="${GO_VER##*.}"
  if [ "${GO_MAJOR:-0}" -gt 1 ] || { [ "${GO_MAJOR:-0}" -eq 1 ] && [ "${GO_MINOR:-0}" -ge 21 ]; }; then
    NEED_GO_INSTALL=0
  fi
fi
if [ "$NEED_GO_INSTALL" = "1" ]; then
  echo "Kein ausreichend aktuelles Go gefunden - installiere offizielles Go-Tarball..."
  case "$(dpkg --print-architecture)" in
    arm64) GOTAR_ARCH="arm64" ;;
    armhf) GOTAR_ARCH="armv6l" ;;
    amd64) GOTAR_ARCH="amd64" ;;
    *) GOTAR_ARCH="arm64" ;;
  esac
  GO_BOOTSTRAP_VERSION="go1.24.3"
  curl -fsSL "https://go.dev/dl/${GO_BOOTSTRAP_VERSION}.linux-${GOTAR_ARCH}.tar.gz" -o /tmp/go.tar.gz \
    && rm -rf /usr/local/go \
    && tar -C /usr/local -xzf /tmp/go.tar.gz \
    && rm -f /tmp/go.tar.gz
  export PATH="/usr/local/go/bin:$PATH"
fi
if ! command -v go &>/dev/null; then
  echo "FEHLER: Go-Compiler konnte nicht installiert werden - miraibus kann nicht gebaut werden." >&2
  exit 1
fi
echo "Go-Version: $(go version)"

# ── Bauen in einer root-eigenen Kopie (siehe froniusmqtt/postroot.sh: im
# Upload-Verzeichnis gebaut gibt es "Permission denied" beim Aufraeumen) ──
echo "Baue miraibus aus $PSCRIPTFOLDER/daemon ..."
BUILD_DIR="$(mktemp -d)"
cp -r "$PSCRIPTFOLDER/daemon/." "$BUILD_DIR/"
(
  cd "$BUILD_DIR" || exit 1
  export CGO_ENABLED=0
  # Tests laufen auf dem Entwicklungsrechner; hier nur bauen.
  go mod tidy && go build -o "$BINDIR/miraibus" ./cmd/miraibus
)
BUILD_RC=$?
rm -rf "$BUILD_DIR"
if [ $BUILD_RC -ne 0 ] || [ ! -x "$BINDIR/miraibus" ]; then
  echo "FEHLER: Bauen des miraibus-Binaries fehlgeschlagen." >&2
  exit 1
fi

# ── Einstellungen aus preupgrade.sh zurueckholen (LoxBerry loescht
# "$CFGDIR" bei jedem Update komplett, siehe froniusmqtt) ─────────────────
BACKUP_DIR="/tmp/miraibus-preupgrade-backup"
for f in config.json secret.key api.token mqtt-ca.pem; do
  [ -f "$BACKUP_DIR/$f" ] && cp -a "$BACKUP_DIR/$f" "$CFGDIR/$f"
done
rm -rf "$BACKUP_DIR"

if [ ! -f "$CFGDIR/config.json" ]; then
  cp "$PSCRIPTFOLDER/config/config.json.default" "$CFGDIR/config.json"
fi
chown -R loxberry.loxberry "$CFGDIR" 2>/dev/null || true

# ── systemd + logrotate (Platzhalter selbst ersetzen, siehe froniusmqtt:
# LoxBerry ersetzt sie in templates/system/... NICHT) ─────────────────────
sed \
  -e "s#REPLACELBPBINDIR#$BINDIR#g" \
  -e "s#REPLACELBPCONFIGDIR#$CFGDIR#g" \
  -e "s#REPLACELBPLOGDIR#$LOGDIR#g" \
  -e "s#REPLACEHARDWAREJSON#$HARDWAREJSON#g" \
  "$PSCRIPTFOLDER/templates/system/etc/systemd/system/miraibus.service" > "$SYSTEMDUNIT"
systemctl daemon-reload
systemctl enable miraibus.service
systemctl restart miraibus.service

sed -e "s#REPLACELBPLOGDIR#$LOGDIR#g" \
  "$PSCRIPTFOLDER/templates/system/etc/logrotate.d/miraibus" > /etc/logrotate.d/miraibus

echo "MiraiBus Installation abgeschlossen."
exit 0
