# Deployment

One process serves API, WebSocket, landing page and APK. **Always exactly one replica, whichever database you
choose**: live games are in memory in that process (a second replica would run a second, divergent copy of each
room). Put TLS in front (reverse proxy / ingress) for anything public.

The database is **SQLite** by default (a file next to the server, zero config) or **PostgreSQL** when
`CATAN_DB_DRIVER=postgres`. Schema and behavior are identical; migrations run automatically at startup.

> Scaffold status: the server currently serves probes, auth config, the island, the APK and the landing page.
> Accounts, rooms, games and metrics arrive with wp/backend (docs/WORKPACKAGES.md); the configuration below is
> already validated at startup.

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

Invalid or contradictory values fail startup with every problem listed at once; secret values are never echoed.

### 1.1 Trusted proxies (client IP for rate limits)

Login endpoints are rate-limited per client IP. Behind a reverse proxy or ingress the TCP peer is the proxy, so
without configuration **all clients share one bucket**. Set `CATAN_TRUSTED_PROXIES` to the CIDR(s) the proxy
connects from: the ingress controller **pod CIDR** on Kubernetes (default in `deploy/k8s/base/kustomization.yaml`:
`10.244.0.0/16`, marked `CHANGE ME`), `127.0.0.1/32` for nginx/Caddy on the same host, the compose network gateway
for a proxy on a compose host (the compose file defaults to `172.16.0.0/12`). The server takes the right-most
`X-Forwarded-For` entry that is not itself a trusted proxy. Leave it empty when clients connect directly.

### 1.2 PostgreSQL notes

- Version 14+; compose and tests use 18. Create a dedicated database and role that owns it; the server creates its
  tables on first start (`schema_migrations`; concurrent starters serialize on an advisory lock).
- Use `sslmode=verify-full` for any database reached over a network you do not control; `sslmode=disable` only on
  a private network such as the compose network.
- If the database is not reachable at startup the server retries for 30 s, then exits.

## 2. Build artifacts

```sh
make dist   # dist/catan-server, dist/web/, dist/apk/catan-island.apk (+ .json, if the Android SDK is present)
```

## 3. Modes

### Single binary

```sh
CATAN_DB_PATH=/var/lib/catan-island/catan-island.db CATAN_WEB_DIR=./dist/web \
CATAN_APK_PATH=./dist/apk/catan-island.apk CATAN_OIDC_CLIENT_IDS=<web-client-id> ./dist/catan-server
```
PostgreSQL: add `CATAN_DB_DRIVER=postgres CATAN_DB_DSN_FILE=/etc/catan-island/db-dsn`. Local dev with fake logins:
`make dev`.

### Docker Compose

```sh
make apk                                             # optional: bake the APK into the image
cp deploy/compose/.env.example deploy/compose/.env   # fill CATAN_OIDC_CLIENT_IDS, pick COMPOSE_PROFILES
docker compose -f deploy/compose/docker-compose.yml up -d --build --wait
```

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
Image: multi-stage `deploy/docker/Dockerfile` (node → web, golang → static binary, distroless `nonroot`),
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
keytool -genkeypair -v -keystore ~/catan-island-release.jks -alias catan -keyalg RSA -keysize 4096 -validity 10000
export CATAN_KEYSTORE_PATH=~/catan-island-release.jks CATAN_KEY_ALIAS=catan \
       CATAN_KEYSTORE_PASSWORD=… CATAN_KEY_PASSWORD=…
make apk SERVER_URL=https://catan-island.example.com
```
`SERVER_URL` is the server the app talks to (Gradle property `catan.serverUrl`); without it the APK points at
`http://10.0.2.2:8080` (an emulator on the build host). Without the keystore variables the release APK is
debug-signed. Keep the keystore outside the repo and backed up: losing it means users must uninstall to upgrade.
