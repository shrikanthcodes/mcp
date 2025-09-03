# MCPDB Makefile
# Build all MCPDB components

.PHONY: build clean test lint fmt help install-tools configure quickstart

# Default target
all: build

# Build all binaries
build: build-server build-tool build-configure build-setup build-wizard build-mcpdb

# Build individual components
build-server:
	@echo "🏗️  Building MCPDB Server..."
	@go build -o bin/mcpdb-server ./cmd/server

build-tool:
	@echo "🔧 Building MCPDB CLI Tool..."
	@go build -o bin/mcpdb-tool ./cmd/tool

build-configure:
	@echo "⚙️  Building MCPDB Configuration Wizard..."
	@go build -o bin/mcpdb-configure ./cmd/mcpdb-configure

build-setup:
	@echo "🚀 Building MCPDB Setup Tool..."
	@go build -o bin/mcpdb-setup ./cmd/setup

build-wizard:
	@echo "🧙 Building MCPDB Basic Wizard..."
	@go build -o bin/mcpdb-wizard ./cmd/wizard

build-mcpdb:
	@echo "🤖 Building MCPDB NL→SQL CLI..."
	@go build -o bin/mcpdb ./cmd/mcpdb

# Development builds (with debug info)
build-dev: 
	@echo "🐛 Building development binaries..."
	@go build -gcflags="all=-N -l" -o bin/mcpdb-server-dev ./cmd/server
	@go build -gcflags="all=-N -l" -o bin/mcpdb-tool-dev ./cmd/tool
	@go build -gcflags="all=-N -l" -o bin/mcpdb-configure-dev ./cmd/mcpdb-configure

# Install dependencies
deps:
	@echo "📦 Installing dependencies..."
	@go mod download
	@go mod tidy

# Clean build artifacts
clean:
	@echo "🧹 Cleaning build artifacts..."
	@rm -rf bin/
	@rm -rf dist/
	@go clean -cache

# Run tests
test:
	@echo "🧪 Running tests..."
	@go test -v ./...

# Run tests with coverage
test-coverage:
	@echo "📊 Running tests with coverage..."
	@go test -v -cover ./...
	@go test -v -coverprofile=coverage.out ./...
	@go tool cover -html=coverage.out -o coverage.html

# Lint code
lint:
	@echo "🔍 Linting code..."
	@golangci-lint run

# Format code
fmt:
	@echo "✨ Formatting code..."
	@go fmt ./...
	@goimports -w .

# Install development tools
install-tools:
	@echo "🛠️  Installing development tools..."
	@go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest
	@go install golang.org/x/tools/cmd/goimports@latest

# Run the configuration wizard
configure:
	@echo "🔧 Running configuration wizard..."
	@go run ./cmd/mcpdb-configure

# Quick setup
quick-setup:
	@echo "⚡ Running quick setup..."
	@go run ./cmd/mcpdb-configure --quick

# Smart setup with auto-detection
smart-setup:
	@echo "🧠 Running smart setup..."
	@go run ./cmd/mcpdb-configure --smart

# Detect existing databases
detect:
	@echo "🔍 Detecting existing databases..."
	@go run ./cmd/mcpdb-configure detect

# Run the server (development mode)
run-server:
	@echo "🚀 Starting MCPDB server..."
	@go run ./cmd/server

# Run the CLI tool
run-tool:
	@echo "🔧 Starting MCPDB tool..."
	@go run ./cmd/tool

# Create release builds
release: clean
	@echo "📦 Building release binaries..."
	@mkdir -p dist/linux dist/darwin dist/windows
	
	# Linux builds
	@GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o dist/linux/mcpdb-server ./cmd/server
	@GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o dist/linux/mcpdb-tool ./cmd/tool
	@GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o dist/linux/mcpdb-configure ./cmd/mcpdb-configure
	
	# macOS builds
	@GOOS=darwin GOARCH=amd64 go build -ldflags="-s -w" -o dist/darwin/mcpdb-server ./cmd/server
	@GOOS=darwin GOARCH=amd64 go build -ldflags="-s -w" -o dist/darwin/mcpdb-tool ./cmd/tool
	@GOOS=darwin GOARCH=amd64 go build -ldflags="-s -w" -o dist/darwin/mcpdb-configure ./cmd/mcpdb-configure
	
	# Windows builds
	@GOOS=windows GOARCH=amd64 go build -ldflags="-s -w" -o dist/windows/mcpdb-server.exe ./cmd/server
	@GOOS=windows GOARCH=amd64 go build -ldflags="-s -w" -o dist/windows/mcpdb-tool.exe ./cmd/tool
	@GOOS=windows GOARCH=amd64 go build -ldflags="-s -w" -o dist/windows/mcpdb-configure.exe ./cmd/mcpdb-configure

# Install binaries to system PATH
install: build
	@echo "📦 Installing MCPDB binaries..."
	@sudo cp bin/mcpdb-server /usr/local/bin/
	@sudo cp bin/mcpdb-tool /usr/local/bin/
	@sudo cp bin/mcpdb-configure /usr/local/bin/
	@echo "✅ MCPDB installed to /usr/local/bin/"

# Uninstall binaries from system PATH
uninstall:
	@echo "🗑️  Uninstalling MCPDB binaries..."
	@sudo rm -f /usr/local/bin/mcpdb-server
	@sudo rm -f /usr/local/bin/mcpdb-tool
	@sudo rm -f /usr/local/bin/mcpdb-configure
	@echo "✅ MCPDB uninstalled"

# Docker builds
docker-build:
	@echo "🐳 Building Docker image..."
	@docker build -t mcpdb:latest .

docker-run: docker-build
	@echo "🚀 Running MCPDB in Docker..."
	@docker run -p 8080:8080 -p 9090:9090 -v $(PWD)/config:/app/config mcpdb:latest

# Development environment setup
dev-setup: install-tools
	@echo "🏗️  Setting up development environment..."
	@go mod tidy
	@go mod download
	@mkdir -p bin config data examples/generated
	@echo "✅ Development environment ready"

# Show available commands
help:
	@echo "🚀 MCPDB Build System"
	@echo "===================="
	@echo ""
	@echo "Build Commands:"
	@echo "  build         Build all binaries"
	@echo "  build-server  Build server only"
	@echo "  build-tool    Build CLI tool only"
	@echo "  build-configure Build configuration wizard"
	@echo "  build-mcpdb   Build mcpdb CLI (NL→SQL)"
	@echo "  clean         Clean build artifacts"
	@echo "  release       Build release binaries"
	@echo ""
	@echo "Development Commands:"
	@echo "  deps          Install and tidy dependencies"
	@echo "  test          Run tests"
	@echo "  lint          Lint code"
	@echo "  fmt           Format code"
	@echo "  install-tools Install development tools"
	@echo "  dev-setup     Set up development environment"
	@echo ""
	@echo "Configuration Commands:"
	@echo "  configure     Run configuration wizard"
	@echo "  quick-setup   Run quick setup"
	@echo "  smart-setup   Run smart setup with auto-detection"
	@echo "  detect        Detect existing databases"
	@echo ""
	@echo "Run Commands:"
	@echo "  run-server    Run server in development mode"
	@echo "  run-tool      Run CLI tool"
	@echo ""
	@echo "NL→SQL Commands:"
	@echo "  nl-run        Run natural language query"
	@echo "  eval-nl       Run NL→SQL evaluation suite"
	@echo "  schema-refresh Refresh schema cache"
	@echo "  metrics-dev   Start metrics stack (Prometheus/Grafana)"
	@echo ""
	@echo "Installation Commands:"
	@echo "  install       Install binaries to system"
	@echo "  uninstall     Remove binaries from system"
	@echo ""
	@echo "Docker Commands:"
	@echo "  docker-build  Build Docker image"
	@echo "  docker-run    Run in Docker container"
	@echo ""
	@echo "Quick Start:"
	@echo "  quickstart    Build and configure in one step"

# Create directories
dirs:
	@mkdir -p bin config data examples/generated dist/linux dist/darwin dist/windows

# Quick start - build and configure in one step
quickstart: dirs build quick-setup
	@echo ""
	@echo "🎉 MCPDB is ready to use!"
	@echo "========================"
	@echo ""
	@echo "Start the server:"
	@echo "  ./bin/mcpdb-server"
	@echo ""
	@echo "Or use the CLI tool:"
	@echo "  ./bin/mcpdb-tool --help"

# NL→SQL specific targets (as per NL_SQL_Slice_Plan.md)

.PHONY: nl-run eval-nl schema-refresh metrics-dev

nl-run:
	@MCPDB_MODEL?=gemini-1.5-pro
	@QUESTION?=
	@PROVIDER?=postgres
	@test -n "$(QUESTION)" || (echo "QUESTION required" && exit 1)
	@go run ./cmd/mcpdb nl --provider=$(PROVIDER) "$(QUESTION)"

eval-nl:
	@go test ./internal/eval -run TestNLEval -v -count=1

schema-refresh:
	@PROVIDER?=postgres
	@go run ./cmd/mcpdb schema --provider=$(PROVIDER) --refresh

metrics-dev:
	@echo "🔧 Starting metrics stack (Prometheus + Grafana)..."
	@docker compose up -d prometheus grafana