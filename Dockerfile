# --- Stage 1: build the frontend -------------------------------------------
FROM node:22-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json* ./
RUN npm ci --no-fund --no-audit || npm install --no-fund --no-audit
COPY web/ ./
RUN npm run build

# --- Stage 2: build the Go binary (static, embedded frontend) ---------------
FROM golang:1.24-alpine AS build
WORKDIR /src
ENV CGO_ENABLED=0 GOOS=linux
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ cmd/
COPY internal/ internal/
COPY web/embed.go web/embed.go
COPY --from=web /src/web/dist web/dist/
RUN go build -trimpath -ldflags="-s -w" -o /out/huistaak ./cmd/huistaak \
    && mkdir -p /out/data

# --- Stage 3: minimal runtime image -----------------------------------------
FROM gcr.io/distroless/static-debian12:nonroot
# /data must exist and be writable by nonroot (65532) so that a fresh named
# volume inherits this ownership on first use (Docker volume copy-up).
COPY --from=build --chown=65532:65532 /out/data /data
COPY --from=build /out/huistaak /huistaak
VOLUME ["/data"]
EXPOSE 3552
USER 65532:65532
ENTRYPOINT ["/huistaak"]
