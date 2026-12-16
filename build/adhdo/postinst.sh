#!/bin/sh
set -e

# $1 is "configure" for deb installs and upgrades; $2 is the old version on upgrade.
if ! getent group adhdo >/dev/null; then
	addgroup --system adhdo
fi
if ! getent passwd adhdo >/dev/null; then
	adduser --system --ingroup adhdo --home /var/lib/adhdo --no-create-home \
		--shell /usr/sbin/nologin --gecos "ADHdo" adhdo
fi

install -d -m 0750 -o adhdo -g adhdo /var/lib/adhdo /var/lib/adhdo/files

# The secret signs logins. It is made once and never replaced, so upgrades
# keep everyone signed in.
if [ ! -s /etc/adhdo/secret.env ]; then
	umask 077
	SECRET=$(head -c 48 /dev/urandom | base64 | tr -dc 'A-Za-z0-9' | head -c 48)
	printf 'VIKUNJA_SERVICE_SECRET=%s\n' "$SECRET" > /etc/adhdo/secret.env
fi
chown root:adhdo /etc/adhdo/secret.env
chmod 0640 /etc/adhdo/secret.env

# Nothing to start in chroots or containers without systemd.
if [ -d /run/systemd/system ]; then
	systemctl daemon-reload || true
	if [ -z "$2" ]; then
		# Fresh install: start now and on every boot.
		systemctl enable --now adhdo.service || true
	else
		# Upgrade: restart only if it was running. Database changes apply on start.
		systemctl try-restart adhdo.service || true
	fi
fi
