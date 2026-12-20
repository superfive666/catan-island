# Build context: repo root.  docker build -f deploy/docker/Dockerfile .
# Bakes in dist/apk/ if `make apk` ran first (the directory always exists via .gitkeep).
# Behind a TLS-intercepting proxy, pass its CA for the dependency downloads only (never stored in a layer):
#   docker build --secret id=extra_ca,src=/path/to/ca.pem -f deploy/docker/Dockerfile .
# Base images are pinned by tag and digest (same pins as the sister monopoly project); Dependabot proposes bumps.
# Keep the golang tag in step with the toolchain line in backend/go.mod, and the node major with AGENTS.md and CI
# (Node 24): Dependabot only proposes patch bumps for these two, a new line is a deliberate toolchain upgrade.

FROM node:24.24.0-alpine@sha256:0b019592717d952c939500c73f855a8441f7b6d0b9ad4b4cdcaf086c7de477c4 AS web
RUN corepack enable
WORKDIR /src/web
COPY web/package.json web/pnpm-lock.yaml ./
RUN --mount=type=secret,id=extra_ca,required=false \
    if [ -s /run/secrets/extra_ca ]; then export NODE_EXTRA_CA_CERTS=/run/secrets/extra_ca; fi; \
    pnpm install --frozen-lockfile
COPY web/ ./
RUN pnpm run build

# Harbourmaster admin SPA (docs/ADMIN-DESIGN.md §10.6). Baked in, but only served when CATAN_ADMIN_ADDR is set:
# the admin is off in every shipped manifest.
FROM node:24.24.0-alpine@sha256:0b019592717d952c939500c73f855a8441f7b6d0b9ad4b4cdcaf086c7de477c4 AS admin
RUN corepack enable
WORKDIR /src/admin
COPY admin/package.json admin/pnpm-lock.yaml ./
RUN --mount=type=secret,id=extra_ca,required=false \
    if [ -s /run/secrets/extra_ca ]; then export NODE_EXTRA_CA_CERTS=/run/secrets/extra_ca; fi; \
    pnpm install --frozen-lockfile
COPY admin/ ./
RUN pnpm run build

FROM golang:1.26.12-alpine@sha256:d8fb4fff81351d1107e8cf6e1e542e556dcb78bb55e70631c65813e4a4e685dd AS server
WORKDIR /src/backend
COPY backend/go.mod backend/go.sum ./
RUN --mount=type=secret,id=extra_ca,required=false \
    if [ -s /run/secrets/extra_ca ]; then \
      cat /etc/ssl/certs/ca-certificates.crt /run/secrets/extra_ca > /tmp/ca.pem && export SSL_CERT_FILE=/tmp/ca.pem; \
    fi; \
    go mod download && rm -f /tmp/ca.pem
COPY backend/ ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/catan-server ./cmd/catan-server
# distroless has no shell: create the data dir here so the image (and any fresh named volume) owns it as nonroot.
RUN mkdir -p /out/data

FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab
WORKDIR /app
COPY --from=server /out/catan-server /app/catan-server
COPY --from=server --chown=65532:65532 /out/data /data
COPY --from=web /src/web/dist /app/web
COPY --from=admin /src/admin/dist /app/admin
COPY dist/apk/ /app/apk/
ENV CATAN_HTTP_ADDR=:8080 \
    CATAN_DB_PATH=/data/catan-island.db \
    CATAN_WEB_DIR=/app/web \
    CATAN_APK_PATH=/app/apk/catan-island.apk \
    CATAN_ADMIN_WEB_DIR=/app/admin
VOLUME ["/data"]
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/app/catan-server"]
