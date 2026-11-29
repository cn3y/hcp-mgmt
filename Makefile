.PHONY: build run dev generate clean test htmx

HTMX_VERSION := 2.0.11

generate:
	templ generate ./internal/templates/...

build: generate
	go build -o bin/hcp-mgmt ./cmd/server

run: build
	./bin/hcp-mgmt

dev:
	templ generate --watch ./internal/templates/... &
	go run ./cmd/server

clean:
	rm -rf bin/
	find internal/templates -name '*_templ.go' -delete

test:
	go test ./...

# Re-download vendored HTMX (static/js/htmx.min.js is committed)
htmx:
	curl -fsSL -o static/js/htmx.min.js https://unpkg.com/htmx.org@$(HTMX_VERSION)/dist/htmx.min.js
