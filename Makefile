# Makefile for the Zenfra CLI project development tasks.
# Provides common commands for building, testing, and linting.

.PHONY: build test lint clean install deps coverage test-coverage help contract

# Variables
BINARY_NAME=zenfra
VERSION ?= dev
LDFLAGS=-ldflags="-s -w -X main.version=$(VERSION)"
BUILDFLAGS=-trimpath $(LDFLAGS)

# Default target
.DEFAULT_GOAL := help

build: ## Build the binary
	go build $(BUILDFLAGS) -o $(BINARY_NAME) .

test: ## Run tests
	go test -v -race -coverprofile=coverage.out ./...

# A harness runs this target against a local API with the ZENFRA_CONTRACT_*
# variables of a fresh seed (contract/README.md). It needs: go test as the
# last command, no pipe, no -run or -skip, events on stdout.
contract: build ## Contract tests against a local Zenfra API (contract/README.md)
	ZENFRA_CLI_BIN=$(CURDIR)/$(BINARY_NAME) go test -tags contract -count=1 -json -timeout 3m ./contract

coverage: ## Run tests with coverage report
	go test -v -race -coverprofile=coverage.out ./...
	go tool cover -html=coverage.out -o coverage.html
	@echo "Coverage report generated: coverage.html"

test-coverage: ## Run tests with coverage percentage output
	go test -v -race -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out
	@echo ""
	@echo "📊 Total coverage:"
	@go tool cover -func=coverage.out | grep total | awk '{print "   " $$3}'

lint: ## Run linter
	golangci-lint run

clean: ## Clean build artifacts
	rm -f $(BINARY_NAME)
	rm -f coverage.out coverage.html
	rm -rf dist/

deps: ## Install dependencies
	go mod download
	go mod verify

install: build ## Install the binary to GOPATH/bin
	go install $(BUILDFLAGS) .

build-all: ## Cross-compile for multiple platforms
	mkdir -p dist
	GOOS=linux GOARCH=amd64 go build $(BUILDFLAGS) -o dist/$(BINARY_NAME)-linux-amd64 .
	GOOS=linux GOARCH=arm64 go build $(BUILDFLAGS) -o dist/$(BINARY_NAME)-linux-arm64 .
	GOOS=darwin GOARCH=amd64 go build $(BUILDFLAGS) -o dist/$(BINARY_NAME)-darwin-amd64 .
	GOOS=darwin GOARCH=arm64 go build $(BUILDFLAGS) -o dist/$(BINARY_NAME)-darwin-arm64 .
	GOOS=windows GOARCH=amd64 go build $(BUILDFLAGS) -o dist/$(BINARY_NAME)-windows-amd64.exe .

security: ## Run security scan
	gosec ./...

update: ## Update dependencies
	go get -u ./...
	go mod tidy

verify: deps lint test build ## Verify everything is working
	@echo "✅ All checks passed!"

## Display this help message
help:
	@echo "Zenfra CLI Development Commands:"
	@echo ""
	@awk 'BEGIN {FS = ":.*##"; printf "Usage: make \033[36m<target>\033[0m\n"} /^[a-zA-Z_-]+:.*?##/ { printf "  \033[36m%-15s\033[0m %s\n", $$1, $$2 } /^##@/ { printf "\n\033[1m%s\033[0m\n", substr($$0, 5) } ' $(MAKEFILE_LIST)