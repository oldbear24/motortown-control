# Shortcuts for systems with make. Windows users can run the commands directly.
.PHONY: setup dev web server agent build test lint e2e demo load clean

setup:
	go mod download
	cd web && npm ci

build: web server agent
web:
	cd web && npm run build
server:
	go build -o bin/ ./cmd/server
agent:
	cd web && npm run build:app
	go build -o bin/ ./cmd/agent ./cmd/app ./cmd/telemetry-fixture

# Two terminals: "make dev" for the API and "cd web && npm run dev" for the pages.
dev:
	APP_ALLOW_REGISTRATION=true PB_DATA_DIR=./pb_data go run ./cmd/server serve

test:
	go test ./...
	cd web && npm test
lint:
	test -z "$$(gofmt -l cmd internal data)"
	go vet ./...
	cd web && npm run lint && npm run typecheck
e2e: build
	cd web && npm run e2e
load:
	FLEET_LOAD=60s go test ./internal/backend -run TestLoad -v -count=1

# After pairing this PC with a demo organization.
demo:
	go run ./cmd/agent run --demo
clean:
	rm -rf bin dist web/dist
