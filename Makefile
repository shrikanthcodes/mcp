SHELL := /bin/bash

.PHONY: all fmt vet tidy lint find-large git-gc

all: fmt vet

fmt:
	@echo "Formatting Go code..."
	@gofmt -s -w ./mcpdb || true

vet:
	@echo "Running go vet..."
	@cd mcpdb && go vet ./... || true

tidy:
	@echo "Tidying Go modules..."
	@cd mcpdb && go mod tidy || true

lint:
	@echo "Running golangci-lint (if installed)..."
	@command -v golangci-lint >/dev/null 2>&1 && golangci-lint run ./... || echo "golangci-lint not installed; skip"

find-large:
	@bash scripts/find-large-files.sh 10 50

git-gc:
	@git gc --prune=now --aggressive || true

