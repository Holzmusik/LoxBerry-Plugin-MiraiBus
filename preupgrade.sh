#!/bin/bash
# preupgrade.sh laeuft bei einem UPDATE als User "loxberry", BEVOR LoxBerry
# "config/plugins/miraibus/" komplett loescht. Sichert Einstellungen,
# Schluessel und API-Token ausserhalb davon - postroot.sh stellt sie wieder
# her. Gleiches Muster wie froniusmqtt/EaseeMQTT.
# Parameter: $1=tempfile $2=pname $3=pfolder $4=pversion $5=lbhomedir $6=tempfolder
LBHOMEDIR="${5:-/opt/loxberry}"
PFOLDER="${3:-miraibus}"
CFGDIR="$LBHOMEDIR/config/plugins/$PFOLDER"
BACKUP_DIR="/tmp/miraibus-preupgrade-backup"

mkdir -p "$BACKUP_DIR"
chmod 700 "$BACKUP_DIR"
for f in config.json secret.key api.token mqtt-ca.pem; do
  [ -f "$CFGDIR/$f" ] && cp -a "$CFGDIR/$f" "$BACKUP_DIR/$f"
done
exit 0
