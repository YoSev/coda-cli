.DEFAULT_GOAL := help

BINARY  := _bin/coda
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X github.com/yosev/coda-cli/internal/buildinfo.Version=$(VERSION)

INSTALL_DIR ?= $(shell go env GOBIN)
ifeq ($(INSTALL_DIR),)
INSTALL_DIR := $(shell go env GOPATH)/bin
endif

.PHONY: help build install test test+coverage lint tidy snapshot release+check clean

help: ## Show available targets
	@grep -hE '^[a-zA-Z_+-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-16s\033[0m %s\n", $$1, $$2}'

build: ## Build the binary for this platform (_bin/coda)
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o $(BINARY) .

install: ## Install coda into GOBIN (or GOPATH/bin)
	mkdir -p $(INSTALL_DIR)
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o $(INSTALL_DIR)/coda .

dev: ## Run tests with the race detector
	go run . serve

test: ## Run tests with the race detector
	go test -race ./...

test+coverage: ## Run tests with race detector and coverage (coverage.txt)
	go test -race -coverprofile=coverage.txt -covermode=atomic ./...

lint: ## Run golangci-lint (.golangci.yml)
	golangci-lint run ./...

tidy: ## Tidy go modules
	go mod tidy

snapshot: ## Build all release archives locally with goreleaser (dist/), without publishing
	goreleaser release --snapshot --clean

release+check: ## Validate .goreleaser.yaml
	goreleaser check

clean: ## Remove build artifacts
	rm -rf _bin dist coverage.txt
