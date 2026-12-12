VERSION ?= dev
LDFLAGS := -s -w -X main.version=$(VERSION)

.PHONY: build web test run

build: web
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o bin/jellybox-companion ./cmd/jellybox-companion

web:
	cd web && npm ci && npm run build

test:
	go test ./...

run:
	go run ./cmd/jellybox-companion --data-dir ./data
