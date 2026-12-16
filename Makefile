GO ?= go
FRONTEND_DIR := frontend
VERSION ?= v0.1.0-dev
COMMIT ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
DATE ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS := -s -w -X github.com/rodvieirasilva/process-compose-webui/internal/version.Version=$(VERSION) -X github.com/rodvieirasilva/process-compose-webui/internal/version.Commit=$(COMMIT) -X github.com/rodvieirasilva/process-compose-webui/internal/version.Date=$(DATE) -X github.com/rodvieirasilva/process-compose-webui/internal/version.ReleaseURL=https://github.com/rodvieirasilva/process-compose-webui/releases/tag/$(VERSION)

.PHONY: all build build-amd64 build-all vet test test-e2e frontend clean

all: build

frontend:
	cd $(FRONTEND_DIR) && npm ci && npm run build
	# go:embed cannot reference ../.. — stage the built frontend next to main.go
	rm -rf cmd/process-compose-webui/dist && cp -r $(FRONTEND_DIR)/dist cmd/process-compose-webui/dist

# Cross-compile for the Moto G8 Power (linux/arm64). The frontend must be
# built first: cmd/process-compose-webui embeds frontend/dist via go:embed.
build: frontend
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 $(GO) build -trimpath -ldflags="$(LDFLAGS)" -o process-compose-webui-linux-arm64 ./cmd/process-compose-webui

build-amd64: frontend
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 $(GO) build -trimpath -ldflags="$(LDFLAGS)" -o process-compose-webui-linux-amd64 ./cmd/process-compose-webui

build-all: build build-amd64

vet:
	$(GO) vet ./...
	cd test/mock-pc && $(GO) vet ./...

test:
	mkdir -p .build
	$(GO) test ./internal/... -coverprofile=.build/coverage.out -covermode=atomic
	$(GO) tool cover -func=.build/coverage.out | tail -1

test-e2e: build-amd64
	bash test/run-mock-test.sh

clean:
	rm -f process-compose-webui-linux-arm64 process-compose-webui-linux-amd64
	rm -rf $(FRONTEND_DIR)/dist cmd/process-compose-webui/dist .build
