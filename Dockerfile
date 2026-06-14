# ─── Build stage ──────────────────────────────────────────────────
FROM golang:1.23-alpine AS builder

# templ CLI for code generation
RUN go install github.com/a-h/templ/cmd/templ@v0.2.778

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

# Generate templ files then build
RUN templ generate ./internal/templates/... && \
    CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /hcp-mgmt ./cmd/server

# ─── Runtime stage ────────────────────────────────────────────────
FROM alpine:3.20

RUN apk add --no-cache ca-certificates tzdata

WORKDIR /app

COPY --from=builder /hcp-mgmt ./hcp-mgmt
COPY static ./static

RUN mkdir -p /data

ENV DB_DRIVER=sqlite
ENV DATABASE_URL=/data/hcp.db
ENV PORT=8080

EXPOSE 8080

VOLUME ["/data"]

ENTRYPOINT ["./hcp-mgmt"]
