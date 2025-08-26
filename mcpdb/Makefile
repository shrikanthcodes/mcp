.PHONY: build build-server build-tool test clean run run-tool install deps lint

# Build targets
build: build-server build-tool

build-server:
	@echo "Building MCP server..."
	@go build -o bin/mcpdb-server ./cmd/server

build-tool:
	@echo "Building CLI tool..."
	@go build -o bin/mcpdb-tool ./cmd/tool

# Install dependencies
deps:
	@echo "Installing dependencies..."
	@go mod download
	@go mod tidy

# Test
test:
	@echo "Running tests..."
	@go test ./...

# Lint
lint:
	@echo "Running linter..."
	@golangci-lint run

# Clean
clean:
	@echo "Cleaning build artifacts..."
	@rm -rf bin/

# Run server
run:
	@echo "Starting MCP server..."
	@go run ./cmd/server

# Run tool
run-tool:
	@echo "Running CLI tool..."
	@go run ./cmd/tool

# Install binaries to GOBIN
install: build
	@echo "Installing binaries..."
	@cp bin/mcpdb-server $(GOPATH)/bin/
	@cp bin/mcpdb-tool $(GOPATH)/bin/

# Development helpers
dev-server:
	@echo "Running server in development mode..."
	@air -c .air.toml

# Docker targets
docker-build:
	@echo "Building Docker image..."
	@docker build -t mcpdb:latest .

docker-run: docker-build
	@echo "Running Docker container..."
	@docker run -p 8080:8080 -p 9090:9090 -v $(PWD)/config.yaml:/app/config.yaml mcpdb:latest

# Help
help:
	@echo "Available targets:"
	@echo "  build         - Build both server and tool"
	@echo "  build-server  - Build MCP server only"
	@echo "  build-tool    - Build CLI tool only"
	@echo "  deps          - Install and tidy dependencies"
	@echo "  test          - Run tests"
	@echo "  lint          - Run linter"
	@echo "  clean         - Remove build artifacts"
	@echo "  run           - Run MCP server"
	@echo "  run-tool      - Run CLI tool"
	@echo "  install       - Install binaries to GOBIN"
	@echo "  docker-build  - Build Docker image"
	@echo "  docker-run    - Build and run Docker container"
	@echo "  help          - Show this help"