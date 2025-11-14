.PHONY: build run clean install help test

# Binary name
BINARY=mqtt-capture

# Default config path
# Support both lowercase 'config' and uppercase 'CONFIG'
ifdef config
CONFIG=$(config)
else
CONFIG?=.
endif

# Build the application
build:
	@echo "Building $(BINARY)..."
	go build -o $(BINARY) .
	@echo "Build complete: $(BINARY)"

# Run the application with config parameter
run: build
	@echo "Running $(BINARY) with config path: $(CONFIG)"
	./$(BINARY) -config $(CONFIG)

# Install dependencies
install:
	@echo "Installing dependencies..."
	go mod tidy
	go mod download
	@echo "Dependencies installed"

# Clean build artifacts
clean:
	@echo "Cleaning..."
	rm -f $(BINARY)
	@echo "Clean complete"

# Run tests
test:
	@echo "Running tests..."
	go test -v ./...

# Build for multiple platforms
build-all:
	@echo "Building for multiple platforms..."
	GOOS=linux GOARCH=amd64 go build -o $(BINARY)-linux-amd64 .
	GOOS=darwin GOARCH=amd64 go build -o $(BINARY)-darwin-amd64 .
	GOOS=darwin GOARCH=arm64 go build -o $(BINARY)-darwin-arm64 .
	GOOS=windows GOARCH=amd64 go build -o $(BINARY)-windows-amd64.exe .
	@echo "Multi-platform build complete"

# Show version
version: build
	./$(BINARY) -version

# Help target
help:
	@echo "MQTT Capture Tool - Makefile"
	@echo ""
	@echo "Usage:"
	@echo "  make build              Build the application"
	@echo "  make run                Run the application (default config in current dir)"
	@echo "  make run config=PATH    Run with specific config directory"
	@echo "  make install            Install/update dependencies"
	@echo "  make clean              Remove build artifacts"
	@echo "  make test               Run tests"
	@echo "  make build-all          Build for multiple platforms"
	@echo "  make version            Show application version"
	@echo "  make help               Show this help message"
	@echo ""
	@echo "Examples:"
	@echo "  make run"
	@echo "  make run config=/etc/mqtt-capture"
	@echo "  make run config=./configs/production"
