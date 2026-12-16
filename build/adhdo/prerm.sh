#!/bin/sh
set -e
# Stop and disable only on removal, not while upgrading.
if [ "$1" = "remove" ] && [ -d /run/systemd/system ]; then
	systemctl disable --now adhdo.service || true
fi
