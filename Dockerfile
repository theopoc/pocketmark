ARG BINARY_SOURCE=build

FROM node:26.13.1-alpine@sha256:6bd9ab43c0ec0190ca7b2d193906cb8b7edf6e7f4afa43ddeccd6452710bffb5 AS frontend
WORKDIR /src
COPY frontend/package.json frontend/package-lock.json ./frontend/
RUN --mount=type=cache,target=/root/.npm npm ci --prefix frontend --ignore-scripts --no-audit --no-fund
COPY frontend ./frontend
COPY internal/webui/static ./internal/webui/static
RUN npm run build --prefix frontend

FROM golang:1.27.4-alpine@sha256:70bd7ddea8b6cbe5d6943cde279d6b67feb10cc924fb9100d1d8757c1575b280 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY --from=frontend /src/internal/webui/static ./internal/webui/static
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o /pocketmark ./cmd/pocketmark

# Release CI supplies its validated executable in a minimal build context.
FROM scratch AS prebuilt
COPY --chmod=0755 pocketmark /pocketmark

FROM ${BINARY_SOURCE} AS binary

FROM alpine:3.24@sha256:f59abe656b692d901e184be3445e084786602108599d2a51d229c0f5a48c71bf AS runtime
# CVE-2026-4738 is fixed in Alpine's zlib 1.4-r0; OpenSSL 3.5.10-r0 clears the high CVEs
# reported against 3.5.9 (CVE-2026-84786, -107493, -107494, -121482, -124709).
# BusyBox 1.37.0-r32 fixes CVE-2026-140044 (busybox, busybox-binsh, ssl_client).
RUN apk add --no-cache --upgrade ca-certificates postgresql18-client 'zlib>=1.4-r0' 'libssl3>=3.5.10-r0' 'libcrypto3>=3.5.10-r0' 'busybox>=1.37.0-r32' 'busybox-binsh>=1.37.0-r32' 'ssl_client>=1.37.0-r32' && addgroup -g 10001 pocketmark && adduser -D -H -u 10001 -G pocketmark pocketmark && mkdir /data && chown pocketmark:pocketmark /data
COPY --from=binary /pocketmark /usr/local/bin/pocketmark
USER 10001:10001
ENV POCKETMARK_DATA=/data POCKETMARK_LISTEN=0.0.0.0:8090 GOMEMLIMIT=32MiB
EXPOSE 8090
VOLUME /data
HEALTHCHECK --interval=30s --timeout=3s CMD wget -q -O /dev/null http://127.0.0.1:8090/healthz || exit 1
ENTRYPOINT ["pocketmark"]
