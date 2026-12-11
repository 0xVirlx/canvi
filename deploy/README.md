# Running Canvi behind a reverse proxy

Canvi normally sits behind `tailscale serve`, which sets the identity header and
keeps the port on loopback. The files here run it as a container instead, behind
a Caddy that already terminates TLS, reached over a Docker network. Two flags
make that safe:

- `--trust-proxy` — lets `serve` listen on `0.0.0.0:7070` instead of refusing a
  non-loopback address. Without it, `serve` is unchanged.
- `--identity-header Remote-User` — the header that carries the login. Caddy
  sets it for every allowed request here, so the network edge (LAN and tailnet)
  is the access control: keep the site off the public internet (no
  `tailscale funnel`, no published port).

Everything below names `canvi.example.com`, a Docker host, and `you@example.com`.
Use your own names and your own login.

## 1. The container

The data folder sits beside the compose file and is owned by the same
`UID:GID` the container runs as; `1000:1000` is the first person on a normal
Linux machine. Change `user:` in the compose file if your host differs.

```sh
mkdir -p data
docker compose up -d --build      # builds canvi:local from this checkout, pull_policy: never
docker compose logs --tail 20     # "canvi: serving https://canvi.example.com on 0.0.0.0:7070"
```

Nothing is published: `docker ps` shows no port for `canvi`. Updating is a
`git pull` in the checkout, then `docker compose up -d --build` again.

## 2. Caddy

Paste [`Caddyfile.snippet`](Caddyfile.snippet) inside the site block that
answers for your own domain, and check it before reloading:

```sh
docker exec caddy caddy validate --config /etc/caddy/Caddyfile
docker exec caddy caddy reload --config /etc/caddy/Caddyfile
```

It answers only for `canvi.example.com`, only from `private_ranges` and
`100.64.0.0/10` (the tailnet), and everything else gets a 403. `flush_interval
-1` is required: `/api/events` is a stream, and `canvi node` and the shell's
live updates stall behind a buffering proxy.

If your Caddyfile is bind-mounted over NFS, a mount can hold a stale file
handle: the reload then succeeds and still serves the previous file. If the new
block does not take effect, recreate the container so it opens the file again:

```sh
docker compose up -d --force-recreate caddy
```

## 3. DNS and a smoke test

Point the name at the host in whatever your network resolves with — a
local/split-horizon DNS resolver, `/etc/hosts`, or a rewrite rule if you run
your own resolver:

```
canvi.example.com -> 192.0.2.10
```

If the same resolver answers for the tailnet too (split DNS), one record covers
both. Then:

```sh
curl --resolve canvi.example.com:443:192.0.2.10 https://canvi.example.com/api/me
# {"login":"you@example.com","url":"https://canvi.example.com"}
```

An empty `login` or a 403 means the request did not come from an allowed range;
a 421 means the `Host` Caddy forwarded is not the server's own address.

## 4. A client machine

The command talks to the server; it never runs one. On each machine that
publishes, either build it from a clone of this fork:

```sh
git clone https://github.com/0xVirlx/canvi.git
cd canvi && CGO_ENABLED=0 go build -o ~/.local/bin/canvi .
```

or download the release build:

```sh
curl -fsSL -o ~/.local/bin/canvi.new \
  https://github.com/0xVirlx/canvi/releases/latest/download/canvi-linux-amd64
chmod 755 ~/.local/bin/canvi.new && mv ~/.local/bin/canvi.new ~/.local/bin/canvi

mkdir -p ~/.config/canvi
echo https://canvi.example.com > ~/.config/canvi/url
canvi doctor     # server reachable, identity, server's own address, t3 command
```

Install the skills where the harness reads them, and the one rule that tells an
agent to use Canvi as its canvas:

```sh
mkdir -p ~/.agents/skills/canvi ~/.agents/skills/canvi-deploy
canvi skill            > ~/.agents/skills/canvi/SKILL.md
canvi skill deploy     > ~/.agents/skills/canvi-deploy/SKILL.md
```

Then let `canvi node` deliver "Send to agent" comments to the agent sessions on
this machine, as a `systemd --user` unit:

```ini
# ~/.config/systemd/user/canvi-node.service
[Unit]
Description=Canvi: deliver comments and machine chats to T3 on this machine
After=network-online.target

[Service]
ExecStart=%h/.local/bin/canvi node
Restart=always
RestartSec=3
UMask=0077
NoNewPrivileges=yes

[Install]
WantedBy=default.target
```

```sh
systemctl --user daemon-reload
systemctl --user enable --now canvi-node
journalctl --user -u canvi-node -f   # "canvi node: HOST watching https://canvi.example.com as you@example.com"
```

`canvi node` delivers only to sessions that published from this machine, and it
needs the `t3` command — `canvi doctor` says whether it found one. If your
agents live elsewhere, give it a command of your own with `--deliver-cmd PATH`
(or `CANVI_DELIVER_CMD`): it is run directly, never through a shell, with the
thread as its one argument and the prompt on its stdin.

## 5. Blobs, and a sweep

A version names its files by hash, and the bytes are kept once, so nothing a
version names is ever removed. Replacing a file does leave the old bytes behind,
and `blobs/` only grows. `canvi gc` removes the blobs no version names:

```sh
canvi gc --data ./data --dry-run   # what it would remove
canvi gc --data ./data             # and then remove it
```

In a container, run the same command through the image:
`docker exec canvi canvi gc --data /data --dry-run`.

A sweep keeps every blob newer than `--min-age` (default `1h`), so an upload that
is in progress is never taken, and it removes nothing at all if one version file
cannot be read. It can run while the server does.

The container can also do this itself, with no cron job and no host timer to
keep alive: `serve --gc-interval DURATION` sweeps on that clock for as long as
the server runs, keeping blobs younger than 24 hours. The compose file in this
directory already asks for a weekly sweep:

```yaml
    command:
      # ...
      - --gc-interval
      - 168h
```

`docker logs canvi` then says `canvi: periodic gc every 168h0m0s (min-age 24h)`
at startup, and `canvi: gc removed N blobs (B bytes)` after each sweep that
found something. Without the flag nothing is swept automatically, and the manual
command above stays available.
