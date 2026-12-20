# Deployment

The production setup for **catan.superfive.org** (landing) and **catan-server.superfive.org** (game server) is
§7: Docker Compose, with Caddy for TLS.

One process serves API, WebSocket, landing page and APK. **Always exactly one replica, whichever database you
choose**: live games are in memory in that process (a second replica would run a second, divergent copy of each
room). Put TLS in front (reverse proxy / ingress) for anything public.

The database is **SQLite** by default (a file next to the server, zero config) or **PostgreSQL** when
`CATAN_DB_DRIVER=postgres`. Schema and behavior are identical; migrations run automatically at startup.

> v0.1.0 serves everything below: probes, auth, profile, rooms, games over REST + WebSocket, the APK and the landing
> page. There is no Prometheus metrics listener in v0.1.0 (docs/WORKPACKAGES.md, v0.1.0 release status): monitor
> through the JSON logs and the probes.

## 1. Configuration (env)

| Variable | Default | Notes |
|---|---|---|
| `CATAN_ENV` | `production` | `development` enables dev-only features when also flagged |
| `CATAN_HTTP_ADDR` | `:8080` | public listener (API, WebSocket, landing, APK) |
| `CATAN_DB_DRIVER` | `sqlite` | `sqlite` or `postgres` |
| `CATAN_DB_PATH` | `./data/catan-island.db` | SQLite only; parent dir must be writable; WAL files live beside it |
| `CATAN_DB_DSN` | *(empty)* | PostgreSQL only, required there. Contains a password: prefer `_FILE`. Setting it with `sqlite` is a startup error |
| `CATAN_DB_DSN_FILE` | *(empty)* | file holding the DSN (Docker/Kubernetes secret mount); mutually exclusive with `CATAN_DB_DSN` |
| `CATAN_DB_MAX_CONNS` | `10` | PostgreSQL pool size (1–200). SQLite always uses one connection |
| `CATAN_OIDC_ISSUER` | `https://accounts.google.com` | must be https |
| `CATAN_OIDC_CLIENT_IDS` | *(empty)* | comma list of accepted audiences; the first is returned to clients as `google_client_id`. Empty = Google login off |
| `CATAN_AUTH_DEV_LOGIN` | `false` | needs `CATAN_ENV=development`; startup fails otherwise |
| `CATAN_SESSION_TTL` | `720h` | |
| `CATAN_TURN_TIMEOUT` | `60s` | human turn clock; then the bot plays the seat (ARCHITECTURE §6.0) |
| `CATAN_SETUP_TIMEOUT` | `30s` | each setup placement |
| `CATAN_DISCARD_TIMEOUT` | `20s` | each seat that must discard on a seven |
| `CATAN_ROBBER_TIMEOUT` | `20s` | the robber move |
| `CATAN_TRADE_TIMEOUT` | `20s` | trade responders, then the proposer's confirm |
| `CATAN_TURN_HARD_CAP` | `180s` | wall-clock cap per turn, pauses included; ≥ `CATAN_TURN_TIMEOUT` (ARCHITECTURE §6.2) |
| `CATAN_ANIM_GRACE` | `1500ms` | added before every human clock, 0–5s (ARCHITECTURE §6.4) |
| `CATAN_BOT_DELAY` | `800ms` | bot pacing |
| `CATAN_BOT_DEADLINE` | `3s` | per `bot.Decide` call, max 10s; then the fallback move (ARCHITECTURE §6.1) |
| `CATAN_WEB_DIR` | *(empty)* | static landing dir (`dist/web`); empty = not served. Directory listings are never rendered |
| `CATAN_APK_PATH` | *(empty)* | path to `catan-island.apk`; metadata read from `<path>.json`; empty = download 404 |
| `CATAN_LOG_LEVEL` | `info` | JSON logs to stdout: `debug`, `info`, `warn`, `error` |
| `CATAN_TRUSTED_PROXIES` | *(empty)* | comma list of CIDRs whose `X-Forwarded-For` is believed (§1.1); `/0` is rejected |
| `CATAN_ADMIN_ADDR` | *(empty)* | Harbourmaster admin listener (`host:port`/`:port`, §8). Empty = admin **off**: nothing bound, nothing reachable. Must differ from the `CATAN_HTTP_ADDR` port |
| `CATAN_ADMIN_PASSWORD_HASH` | *(empty)* | operator bcrypt hash (`catan-server -admin-hash`); cost ≥ 12 in production; never echoed. Prefer `_FILE` |
| `CATAN_ADMIN_PASSWORD_HASH_FILE` | *(empty)* | file holding the hash (secret mount); mutually exclusive with the variable |
| `CATAN_ADMIN_PASSWORD` | *(empty)* | plaintext, **development only** (≥ 12 chars): startup error with `CATAN_ENV=production`; exclusive with the hash |
| `CATAN_ADMIN_ALLOWED_CIDRS` | `127.0.0.0/8,::1/128` | TCP peers allowed on the admin listener (`X-Forwarded-For` is never read there); `/0` rejected |
| `CATAN_ADMIN_SESSION_TTL` | `8h` | admin session absolute lifetime, 15m–24h |
| `CATAN_ADMIN_IDLE_TIMEOUT` | `30m` | admin session idle timeout, 5m–4h, ≤ the TTL |
| `CATAN_ADMIN_WEB_DIR` | *(empty)* | built admin SPA (`dist/admin`; `/app/admin` in the image); empty = API only |

Invalid or contradictory values fail startup with every problem listed at once; secret values are never echoed.

### 1.1 Trusted proxies (client IP for rate limits)

Login endpoints are rate-limited per client IP. Behind a reverse proxy or ingress the TCP peer is the proxy, so
without configuration **all clients share one bucket**. Set `CATAN_TRUSTED_PROXIES` to the CIDR(s) the proxy
connects from: the ingress controller **pod CIDR** on Kubernetes (default in `deploy/k8s/base/kustomization.yaml`:
`10.244.0.0/16`, marked `CHANGE ME`), `127.0.0.1/32` for nginx/Caddy on the same host, the compose network for
a proxy inside compose such as the Caddy of §7, or the compose network gateway for a proxy on a compose host (the
compose file defaults to `172.16.0.0/12`, which covers both on Docker's default subnets). The server takes the
right-most `X-Forwarded-For` entry that is not itself a trusted proxy. Leave it empty when clients connect directly.

### 1.2 PostgreSQL notes

- Version 14+; compose and tests use 18. Create a dedicated database and role that owns it; the server creates its
  tables on first start (`schema_migrations`; concurrent starters serialize on an advisory lock).
- Use `sslmode=verify-full` for any database reached over a network you do not control; `sslmode=disable` only on
  a private network such as the compose network.
- If the database is not reachable at startup the server retries for 30 s, then exits.

## 2. Build artifacts

```sh
make dist   # dist/catan-server, dist/web/, dist/admin/, dist/apk/catan-island.apk (+ .json, if the Android SDK is present)
```

## 3. Modes

### Single binary

```sh
CATAN_DB_PATH=/var/lib/catan-island/catan-island.db CATAN_WEB_DIR=./dist/web \
CATAN_APK_PATH=./dist/apk/catan-island.apk CATAN_OIDC_CLIENT_IDS=<web-client-id> ./dist/catan-server
```
PostgreSQL: add `CATAN_DB_DRIVER=postgres CATAN_DB_DSN_FILE=/etc/catan-island/db-dsn`. Local dev with fake logins:
`make dev` (also starts the admin on `127.0.0.1:8081`, password `harbourmaster-dev`, §8).

### Docker Compose

```sh
make apk                                             # optional: bake the APK into the image
cp deploy/compose/.env.example deploy/compose/.env   # fill CATAN_OIDC_CLIENT_IDS, pick COMPOSE_PROFILES
docker compose -f deploy/compose/docker-compose.yml up -d --build --wait
```
This is the plain variant: the server alone on `:8080`, no TLS (local use, or behind a proxy you run yourself).
With `-f`, the `COMPOSE_FILE` line that `.env.example` sets is ignored. The public two-hostname variant with
automatic TLS adds `docker-compose.domains.yml` (§7).

| Profile | Services | Data |
|---|---|---|
| `sqlite` (default) | `server` | named volume `catan-data` at `/data` |
| `postgres` | `server-pg` + `postgres` (PostgreSQL 18, health-gated, not published) | named volume `catan-pg` |

For `postgres`, create the credentials once as file secrets (git-ignored; never put them in `.env`):
```sh
cd deploy/compose && chmod 700 secrets
pw=$(openssl rand -hex 24)
printf '%s' "$pw" > secrets/pg_password
printf 'postgres://catan:%s@postgres:5432/catan?sslmode=disable' "$pw" > secrets/db_dsn
chmod 644 secrets/pg_password secrets/db_dsn && unset pw
```
Image: multi-stage `deploy/docker/Dockerfile` (node → web and admin SPA, golang → static binary, distroless `nonroot`),
healthcheck via `catan-server -healthcheck`. Behind a TLS-intercepting proxy, pass its CA to the build only:
`docker build --secret id=extra_ca,src=<ca.pem> -f deploy/docker/Dockerfile -t catan-server:local .`.

### Kubernetes (Kustomize)

There is no published image: build and push your own, then point `images:` in `deploy/k8s/base/kustomization.yaml`
at it.
```sh
kubectl create namespace catan-island
kubectl -n catan-island create secret generic catan-oidc --from-literal=CATAN_OIDC_CLIENT_IDS=<web-client-id>
kubectl apply -k deploy/k8s            # SQLite: StatefulSet (replicas: 1) + PVC 1Gi, Service, Ingress
# or PostgreSQL (external database; no PVC):
kubectl -n catan-island create secret generic catan-db \
  --from-literal=dsn='postgres://catan:<password>@<host>:5432/catan?sslmode=verify-full'
kubectl apply -k deploy/k8s/postgres
```
Edit `base/ingress.yaml` for the host; the Ingress terminates TLS with the `catan-island-tls` Secret and must allow
WebSocket upgrades and long-lived connections (nginx: `proxy-read-timeout: "3600"`, already set). Never scale beyond
1 replica.

### Verifying a deployment

`make -C e2e check` runs the e2e suite against a server it builds and starts itself (SQLite;
`CATAN_E2E_DB_DSN=<postgres DSN>` for PostgreSQL). `make -C e2e compose` runs it against both compose variants.
Any other dev-mode deployment: `CATAN_E2E_URL=<url> make -C e2e test`. Never enable dev login on a real deployment.

## 4. Operations

- **Health:** `/healthz` (liveness) and `/readyz` (readiness: database reachable; fails as soon as shutdown begins).
- **Logs:** JSON to stdout. Tokens, DSNs, query strings, bodies, hands and deck orders are never logged.
- **Shutdown (SIGTERM):** readiness fails; live WebSockets close with 1001 Going Away (clients reconnect with
  backoff); in-flight HTTP drains for up to 10 s; the database closes last. Kubernetes adds a 5 s `preStop` sleep.
- **Backups:** SQLite: `sqlite3 catan-island.db ".backup backup.db"` (safe while running). PostgreSQL:
  `pg_dump -Fc catan > catan.dump`. Backups contain the deck order of running games (`games.init_json`): keep them
  as private as the live database (SECURITY.md §1).

## 5. Google Cloud OIDC setup (one-time, by the owner)

1. Google Cloud Console → create project → **OAuth consent screen**: External, app name **CatIsland**, scopes
   `openid`, `profile`.
2. **Credentials → OAuth client ID → Web application** (no redirect URIs). Its client id goes in
   `CATAN_OIDC_CLIENT_IDS`; the app receives it from `/api/v1/auth/config`.
3. **Credentials → OAuth client ID → Android**: package `io.github.superfive666.catanisland`, SHA-1 of each signing
   certificate (debug and release).
4. Restart the server; `GET /api/v1/auth/config` now returns `google_client_id`.

## 6. APK signing (release)

```sh
# once: ~/.catan-island/release.keystore + release.env (android/README.md, "Release signing and installing")
. ~/.catan-island/release.env
make apk SERVER_URL=https://catan-server.superfive.org   # the production game host (§7.3)
```
`SERVER_URL` is the server the app talks to (Gradle property `catan.serverUrl`); without it the APK points at
`http://10.0.2.2:8080` (an emulator on the build host). Without the keystore variables the release APK is
debug-signed. Keep the keystore outside the repo and backed up: losing it means users must uninstall to upgrade.

## 7. Production on two hostnames (catan.superfive.org / catan-server.superfive.org)

### 7.1 Architecture

```
                 ┌──────────────────────── one Docker host ─────────────────────────┐
 browsers ──────▶│ :80/:443  caddy ── catan.superfive.org ─────────┐                 │
                 │           (TLS)    /, /assets/*, /download/*,    │                 │
                 │                    /api/v1/app/latest           ▼                 │
 Android app ───▶│                ── catan-server.superfive.org ──▶ app:8080 ──▶ postgres
 (REST + WSS)    │                    /api/v1/*, /api/v1/ws        (catan-server)   (private)
                 └───────────────────────────────────────────────────────────────────┘
```

| Hostname | Serves | Everything else |
|---|---|---|
| `catan.superfive.org` (`SITE_DOMAIN`) | landing page, `/download/catan-island.apk`, `/api/v1/app/latest` | other `/api/*` → JSON 404 |
| `catan-server.superfive.org` (`SERVER_DOMAIN`) | the whole API, WebSocket `/api/v1/ws`, probes | `/` → 302 to the landing host |

Files: `deploy/compose/docker-compose.yml` (server, PostgreSQL) + `deploy/compose/docker-compose.domains.yml`
(Caddy overlay) + `deploy/caddy/Caddyfile` + `deploy/compose/.env` (from `.env.example`).

**Why the Go server keeps hosting the landing page** (rather than a separate static host or Caddy `file_server`):
the server already serves the page, the APK and the APK metadata from one image, so all three always match. The
page reads `/api/v1/app/latest` same-origin, so there is no CORS and no second build or upload pipeline. Caddy only
terminates TLS and routes by hostname. That is three containers in production (caddy, server, postgres) and two
for the PoC (caddy, server), with nothing else to keep in sync.

**WebSockets:** Caddy proxies the upgrade natively. It sets no read timeout on upgraded connections, and the server's
ping/pong detects dead peers. On a Caddy config reload, open sockets are kept for 5 minutes (`stream_close_delay`)
instead of being cut. A server restart closes them with 1001, and the app reconnects with backoff (§4).

**Client IPs:** Caddy is the edge. It overwrites any client-sent `X-Forwarded-For` with the real peer address, and
the server trusts that one hop through `CATAN_TRUSTED_PROXIES` (§1.1; default `172.16.0.0/12`, which covers
Docker's default compose subnets). If `docker network inspect catan-island_default` shows a subnet outside it (for
example `192.168.x.0/20` on a host with many networks), set `CATAN_TRUSTED_PROXIES` to that subnet. Only Caddy
publishes ports; the server and PostgreSQL are reachable on the compose network only.

### 7.2 DNS records (superfive.org zone)

| Name | Type | Value | Notes |
|---|---|---|---|
| `catan.superfive.org` | `A` | public IPv4 of the Docker host | |
| `catan-server.superfive.org` | `CNAME` | `catan.superfive.org` | or a second `A` to the same IPv4 |
| both | `AAAA` | the host's IPv6 | **only** if the host is really reachable over IPv6 on 80/443; Let's Encrypt prefers IPv6, and a broken AAAA fails issuance |
| `superfive.org` | `CAA` | `0 issue "letsencrypt.org"` | only needed if the zone already has CAA records; otherwise leave it |

- TTL 300 s for the first rollout makes a host move cheap.
- Behind a DNS provider's proxy (for example Cloudflare's orange cloud), set both records to **DNS only**.
  Otherwise the provider terminates TLS itself, and Caddy's validation and the client IP (§7.1) no longer work as
  described.
- Host firewall / security group: inbound `80/tcp`, `443/tcp`, `443/udp` (HTTP/3, optional). Nothing else.

### 7.3 First rollout

Host: Linux with Docker Engine and Compose **v2.24+** (`!reset` and optional `depends_on` in the overlay).

1. **APK for the production server**, built where the Android SDK and the release keystore live (§6):
   ```sh
   . ~/.catan-island/release.env
   make apk SERVER_URL=https://catan-server.superfive.org
   ```
   The URL is compiled into the APK. A release APK refuses cleartext, so it must be the `https://` game host. Copy
   `dist/apk/catan-island.apk` and `catan-island.apk.json` into `dist/apk/` of the checkout on the Docker host; the
   image build bakes them in.
2. **Secrets** (PostgreSQL password + DSN, git-ignored, never in `.env`): the commands under §3, Docker Compose.
3. **Settings**: `cp deploy/compose/.env.example deploy/compose/.env` and fill in `ACME_EMAIL`. Set
   `CATAN_OIDC_CLIENT_IDS` once §5 is done (it can be empty for the first boot; Google sign-in is then off).
   `CATAN_IMAGE` names the release (for example `catan-server:0.1.0`, §7.6).
4. **DNS** (§7.2). Wait until `dig +short catan.superfive.org catan-server.superfive.org` returns the host's IP.
5. **Start** (from `deploy/compose/`, where `.env` puts both compose files and the profile in effect):
   ```sh
   cd deploy/compose
   docker compose build
   docker compose up -d --wait
   docker compose logs caddy | grep -i 'certificate obtained'   # one line per hostname
   ```
   TLS needs no further steps. Caddy obtains and renews Let's Encrypt certificates for both names as soon as DNS
   points at the host, and redirects http to https. To rehearse first without touching rate limits, set
   `ACME_CA=https://acme-staging-v02.api.letsencrypt.org/directory` in `.env`, then unset it and
   `docker compose up -d caddy`.
6. **Check**:
   ```sh
   curl -sI https://catan.superfive.org/ | head -1                    # HTTP/2 200
   curl -s https://catan.superfive.org/api/v1/app/latest              # version, sha256, size
   curl -s https://catan-server.superfive.org/readyz                  # {"status":"ok"}
   curl -s https://catan-server.superfive.org/api/v1/auth/config      # dev_login_enabled must be false
   ```
   Then sign in from the APK. The 6-digit room flow and the WebSocket run against `catan-server.superfive.org`.
7. **Google sign-in** (§5): add the Android OAuth client with the **release** certificate's SHA-1, set
   `CATAN_OIDC_CLIENT_IDS` to the Web client id, then run `docker compose up -d --wait`.

**Rehearsal on a laptop:** set `SITE_DOMAIN=catan.localhost`, `SERVER_DOMAIN=catan-server.localhost`,
`HTTP_PORT=8088` and `HTTPS_PORT=8443` in `.env`. Caddy then issues certificates from its internal CA. Test with
`curl -k --resolve catan.localhost:8443:127.0.0.1 https://catan.localhost:8443/`, and the same for the game host.

### 7.4 PostgreSQL: database, migrations, credentials

- **Database and role:** on the first start with an empty `catan-pg` volume, the `postgres:18-alpine` image creates
  role `catan` (password from `secrets/pg_password`) and database `catan`, which that role owns. No manual
  `CREATE DATABASE` is needed.
- **Migrations:** automatic. The server applies its embedded migrations at startup in one transaction each, under
  an advisory lock, and records them in `schema_migrations`. Inspect with
  `docker compose exec postgres psql -U catan -d catan -c 'table schema_migrations'`.
- **Password rotation:** `POSTGRES_PASSWORD_FILE` is read only when the volume is initialised. To rotate, run
  `ALTER ROLE catan PASSWORD '…'` in `psql`, then rewrite `secrets/pg_password` and `secrets/db_dsn`, then
  `docker compose up -d --wait --force-recreate server-pg`.
- The DSN uses `sslmode=disable` because traffic never leaves the private compose network (§1.2). PostgreSQL has no
  published port.

### 7.5 Backups, and PoC (SQLite) → production (PostgreSQL)

Backups contain the deck order of running games: store them like the database itself (SECURITY.md §1).

| What | How | Restore |
|---|---|---|
| PostgreSQL (prod) | `docker compose exec -T postgres pg_dump -U catan -d catan -Fc > catan-$(date +%F).dump` (online; daily via cron, keep off-host) | `docker compose stop server-pg`, then `docker compose exec -T postgres pg_restore -U catan -d catan --clean --if-exists < file.dump`, then `docker compose start server-pg` |
| SQLite (PoC) | `docker compose stop server`, then `docker run --rm -v catan-island_catan-data:/data:ro -v "$PWD":/backup alpine:3 tar czf /backup/catan-data-$(date +%F).tgz -C /data .`, then `docker compose start server` (a clean stop checkpoints the WAL into the single `.db`) | the same `docker run`, extracting into the volume with the server stopped |
| Secrets and settings | `deploy/compose/secrets/`, `deploy/compose/.env`, the release keystore (§6) | copy back |
| Certificates | `caddy-data` volume, optional: Caddy re-issues if it is lost (mind Let's Encrypt's rate limits on repeats) | |

**PoC → production.** The PoC is the same stack with `COMPOSE_PROFILES=sqlite`: same hostnames, same Caddy, same
APK. Only the database differs, so switching changes no DNS and needs no new APK.

1. `docker compose down` (keeps every volume, including `catan-data` as a fallback). Do not skip this step: both
   variants answer to the same internal name `app`, so they must never run side by side.
2. Create the secrets (§3), set `COMPOSE_PROFILES=postgres` in `.env`, then run `docker compose up -d --wait`.

v0.1.0 has **no automatic data copy** from SQLite to PostgreSQL. A fresh PostgreSQL database means accounts are
recreated on the next Google sign-in (same Google account, new profile: nickname and win/loss record start over),
existing sessions log out, and open rooms are gone. For a PoC that is the intended trade-off. Copying rows by hand
is possible because both dialects have the same tables (`backend/internal/store/migrations/`), but it is untested,
so do it only from a backup. To fall back, run `down`, set the profile back to `sqlite` and run `up`; the old
volume is untouched.

### 7.6 Releases and rollback

```sh
# release: back up first (§7.5), then build under a new tag
sed -i 's/^CATAN_IMAGE=.*/CATAN_IMAGE=catan-server:0.1.1/' .env
docker compose build && docker compose up -d --wait
# rollback: point back at the previous tag (still in the local image store) and recreate
sed -i 's/^CATAN_IMAGE=.*/CATAN_IMAGE=catan-server:0.1.0/' .env
docker compose up -d --wait
```

- The APK and landing page are inside the image, so a rollback also rolls back the download. Phones that already
  installed a newer `version_code` keep it, because Android does not downgrade.
- Migrations only move forward. An older binary applies only the migrations it knows and ignores newer rows in
  `schema_migrations`, so rolling back works while new migrations are additive. If a release's migration changed
  existing tables, restore the pre-release backup instead (§7.5).
- A restart drops live WebSockets (clients reconnect), and in-progress games resume from the database (crash
  recovery). Deploy between games when possible.
- Never `docker compose down -v` on the production host: `-v` deletes the database and certificate volumes.

## 8. Harbourmaster (admin console)

A private operator console (dashboard, analytics, moderation, live tables, audit, system) on a **second listener**
(design: [ADMIN-DESIGN.md](ADMIN-DESIGN.md); verification: [ADMIN-VERIFICATION.md](ADMIN-VERIFICATION.md)). It is
**off** in every shipped manifest. Turning it on takes three deliberate steps: an address, a credential, and a way to
reach the port. Caddy and the Ingress proxy only the public port (`app:8080`), and the public listener answers JSON
404 for `/api/admin/*`.

1. **Credential** (production: a hash, never the plaintext variable):
   ```sh
   printf '%s\n' "$(openssl rand -base64 24)" | tee /dev/tty | ./dist/catan-server -admin-hash > admin_hash
   # keep the printed password in your password manager; the server only ever sees admin_hash (bcrypt, cost 12)
   ```
   `-admin-hash` reads one line from stdin, needs ≥ 16 characters (≤ 72 bytes), and never echoes it.
2. **Enable:** `CATAN_ADMIN_ADDR=127.0.0.1:8081` (single binary) or `:8081` (container),
   `CATAN_ADMIN_PASSWORD_HASH_FILE=<path to admin_hash>`, and `CATAN_ADMIN_WEB_DIR` (`./dist/admin`; the image already
   sets `/app/admin`). The startup log shows `admin listener enabled addr=… allowed_cidrs=… web=true`.
3. **Reach it** over an SSH tunnel: `ssh -L 8081:127.0.0.1:8081 <host>`, then open `http://127.0.0.1:8081/`.
   - **Single binary:** keep the default loopback CIDRs.
   - **Docker Compose:** uncomment `127.0.0.1:8081:8081` in `docker-compose.yml` (loopback of the host only) and set
     `CATAN_ADMIN_ALLOWED_CIDRS` to the Docker bridge the published port arrives from (`172.16.0.0/12` by default);
     the container sees the bridge gateway, not your laptop. Mount the hash as a file secret.
   - **Kubernetes:** set the variables from a Secret and use `kubectl -n catan-island port-forward pod/<pod>
     8081:8081`; `port-forward` connects from the pod's loopback, so the default CIDRs work. Never add 8081 to the
     Service or Ingress.

Behaviour worth knowing: admin sessions live in memory (a restart logs the operator out; at most 5 at once; 30 min
idle, 8 h absolute). Logins are limited to 5/min per IP, and 20 failures in 15 min lock every login for 15 min
(audited as `login_locked`). Every login, logout and moderation action is written to `admin_audit` (append-only, no
API edits it). A banned player's logins get **403 `forbidden` "account suspended"**; clients show the message as-is.
Analytics use a separate read-only database handle (2 connections, 5 s timeout, 60 s cache), so the console cannot
stall games. Concurrency history (`ops_samples`, every 5 min, 400-day retention) and `last_login_at` are recorded
whether or not the admin is on, starting with this release.
