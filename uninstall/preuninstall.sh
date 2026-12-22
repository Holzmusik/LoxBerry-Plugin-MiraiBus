#!/bin/bash
systemctl stop miraibus.service 2>/dev/null
systemctl disable miraibus.service 2>/dev/null
rm -f /etc/systemd/system/miraibus.service
rm -f /etc/logrotate.d/miraibus
systemctl daemon-reload
exit 0
