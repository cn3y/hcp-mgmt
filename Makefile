.PHONY: build run dev generate clean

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
