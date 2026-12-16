#!/bin/sh
set -e
# Purging removes the generated secret. Your tasks in /var/lib/adhdo are kept;
# delete that folder yourself if you really want them gone.
if [ "$1" = "purge" ]; then
	rm -f /etc/adhdo/secret.env
fi
if [ -d /run/systemd/system ]; then
	systemctl daemon-reload || true
fi
