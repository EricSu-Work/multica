# --- Build stage ---
FROM golang:1.26-alpine AS builder

RUN apk add --no-cache git

WORKDIR /src

# Cache dependencies
COPY server/go.mod server/go.sum ./server/
RUN cd server && go mod download

# Copy server source
COPY server/ ./server/

# Build binaries
ARG VERSION=dev
ARG COMMIT=unknown
RUN cd server && CGO_ENABLED=0 go build -ldflags "-s -w -X main.version=${VERSION} -X main.commit=${COMMIT}" -o bin/server ./cmd/server
# 🚨 BUILD GATE (2026-06-26 生產事故防回歸): server binary 必須含 webhook 路由。
# base 線缺 upstream webhook commit (9418d2a2) 會讓 /api/webhooks/autopilots/{token}
# 整套從 binary 消失 (v0.3.10 LINE inbound 斷 37min)。grep -a 等價 strings|grep,
# 不依賴 bash/binutils。缺路由 -> RUN exit 1 -> 整個 image build 失敗,擋上生產。
RUN cd server && \
    if grep -a -q 'api/webhooks/autopilots/' bin/server; then \
        echo "[build-gate] OK: webhook route present in server binary"; \
    else \
        echo "[build-gate] FAIL: webhook route MISSING — base drift (see skill multica-selfhost-cutover §5c)"; \
        exit 1; \
    fi
RUN cd server && CGO_ENABLED=0 go build -ldflags "-s -w -X main.version=${VERSION} -X main.commit=${COMMIT}" -o bin/multica ./cmd/multica
RUN cd server && CGO_ENABLED=0 go build -ldflags "-s -w" -o bin/migrate ./cmd/migrate

# --- Runtime stage ---
FROM alpine:3.21

RUN apk add --no-cache ca-certificates tzdata

WORKDIR /app

COPY --from=builder /src/server/bin/server .
COPY --from=builder /src/server/bin/multica .
COPY --from=builder /src/server/bin/migrate .
COPY server/migrations/ ./migrations/
COPY docker/entrypoint.sh .
RUN sed -i 's/\r$//' entrypoint.sh && chmod +x entrypoint.sh

EXPOSE 8080

ENTRYPOINT ["./entrypoint.sh"]
