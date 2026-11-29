# ─── Build stage ──────────────────────────────────────────────────
FROM golang:1.26-alpine AS builder

# templ CLI for code generation
RUN go install github.com/a-h/templ/cmd/templ@v0.3.1118

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

# Generate templ files then build
RUN templ generate ./internal/templates/... && \
    CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /hcp-mgmt ./cmd/server

# ─── Runtime stage ────────────────────────────────────────────────
FROM alpine:3.23

RUN apk add --no-cache ca-certificates tzdata && \
    addgroup -S -g 10001 app && \
    adduser -S -D -H -u 10001 -G app app && \
    mkdir -p /data && chown app:app /data

WORKDIR /app

COPY --from=builder /hcp-mgmt ./hcp-mgmt
COPY static ./static

# Run unprivileged; only /data is writable for the app user.
USER app

ENV DB_DRIVER=sqlite
ENV DATABASE_URL=/data/hcp.db
ENV PORT=8080

EXPOSE 8080

VOLUME ["/data"]

ENTRYPOINT ["./hcp-mgmt"]
