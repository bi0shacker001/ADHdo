# Install ADHdo in a Debian container on Proxmox

This guide sets up ADHdo in a fresh Debian 12 or 13 container (LXC) on Proxmox, so you can use it from any of your devices.

The package is built from the `unstable` branch every time its tests pass. It runs ADHdo as a system service with a SQLite database, and upgrades keep your tasks, settings and logins.

## 1. Make the container

In Proxmox, create a container from the Debian 12 or Debian 13 template. An unprivileged container is fine.

- **Size:** 1 CPU core, 1 GB of memory and 4 GB of disk are plenty to start.
- **Network:** DHCP or a fixed address, whichever you use for your other containers.

If you plan to use Tailscale inside the container (step 5), stop the container and add these two lines to `/etc/pve/lxc/<container id>.conf` on the Proxmox host, then start it again:

```
lxc.cgroup2.devices.allow: c 10:200 rwm
lxc.mount.entry: /dev/net/tun dev/net/tun none bind,create=file
```

## 2. Add the ADHdo repository and install

Open the container's console (or `pct enter <container id>` on the host) and run, as root:

```
apt update
apt install -y ca-certificates curl
echo "deb [trusted=yes] https://bi0shacker001.github.io/ADHdo unstable main" > /etc/apt/sources.list.d/adhdo.list
apt update
apt install -y adhdo
```

`trusted=yes` is there because the repository isn't signed yet. Downloads still come over HTTPS from GitHub. Once the repository is signed, the line changes to the one at the end of this guide.

## 3. First run

The install starts ADHdo and sets it to start on every boot. Check it with:

```
systemctl status adhdo
```

Sign-up from the web page is off, so make your account here. It asks for a password:

```
runuser -u adhdo -- adhdo user create -u YOURNAME -e you@example.com
```

Then open `http://<container address>:3456` in a browser and sign in.

## 4. Where things live

| What | Where |
| --- | --- |
| Settings | `/etc/adhdo/config.yml` |
| Login secret (made at install) | `/etc/adhdo/secret.env` |
| Database | `/var/lib/adhdo/adhdo.db` |
| Uploaded files | `/var/lib/adhdo/files/` |
| Logs | `journalctl -u adhdo` |

After you change `config.yml`, run `systemctl restart adhdo`. The comments in the file explain each setting.

## 5. Reach it from your other devices

ADHdo listens on port 3456 on every address in the container, so anything on your home network can open `http://<container address>:3456`.

To reach it from outside your home, Tailscale is the simplest safe route. Don't forward port 3456 on your router.

Inside the container (after the step 1 lines are in place):

```
curl -fsSL https://tailscale.com/install.sh | sh
tailscale up
```

Follow the sign-in link it prints. ADHdo is then at `http://<tailscale name>:3456` from any device on your tailnet.

Then put that address in `/etc/adhdo/config.yml` as `publicurl`, for example `publicurl: "http://adhdo:3456/"`, and restart ADHdo. Links in emails and shared pages use it.

If you'd like HTTPS with a real certificate, `tailscale serve --bg 3456` serves ADHdo at `https://<tailscale name>.<tailnet name>.ts.net` instead. Use that address as `publicurl`.

## 6. Upgrade

```
apt update
apt upgrade
```

Upgrades keep `config.yml` as you edited it, keep the login secret, and keep the database. ADHdo updates the database itself when it restarts after an upgrade, so take a backup first (step 7).

## 7. Back up and restore

Back up:

```
systemctl stop adhdo
tar czf /root/adhdo-backup-$(date +%F).tar.gz /var/lib/adhdo /etc/adhdo
systemctl start adhdo
```

Copy the file off the container. A Proxmox backup of the whole container works too.

Restore on a fresh install:

```
systemctl stop adhdo
tar xzf adhdo-backup-YYYY-MM-DD.tar.gz -C /
chown -R adhdo:adhdo /var/lib/adhdo
systemctl start adhdo
```

## Remove

`apt remove adhdo` stops ADHdo and removes the program. Your tasks in `/var/lib/adhdo` and your settings stay. `apt purge adhdo` also removes the settings and the login secret, but still leaves `/var/lib/adhdo`; delete that folder yourself if you want the tasks gone.

## When the repository is signed

If `https://bi0shacker001.github.io/ADHdo/adhdo.asc` exists, the repository is signed. Switch to the signed line:

```
curl -fsSL https://bi0shacker001.github.io/ADHdo/adhdo.asc -o /etc/apt/keyrings/adhdo.asc
echo "deb [signed-by=/etc/apt/keyrings/adhdo.asc] https://bi0shacker001.github.io/ADHdo unstable main" > /etc/apt/sources.list.d/adhdo.list
apt update
```
