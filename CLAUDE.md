# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Overview

mqtt-capture is a lightweight Go application for capturing MQTT traffic from production brokers and saving it to JSONL files for later replay and analysis. The tool provides real-time statistics, automatic reconnection, and graceful shutdown with message buffer flushing.

## Build and Test Commands

```bash
# Install/update dependencies
go mod tidy

# Build the application
go build -o mqtt-capture .
# OR
make build

# Run tests (all packages)
go test -v ./...
# OR
make test

# Run application with default config.yaml in current directory
./mqtt-capture
# OR
make run

# Run with specific config directory
./mqtt-capture -config /path/to/config/dir
# OR
make run config=/path/to/config/dir

# Build for multiple platforms
make build-all

# Show version
./mqtt-capture -version
```

## Architecture

### Component Structure

The application follows a three-layer architecture:

1. **main.go**: Entry point that orchestrates startup, shutdown, and statistics reporting
2. **config**: Configuration loading with Viper (YAML + environment variables)
3. **capture**: Core capture functionality split into three components:
   - **MQTTClient** ([capture/mqtt.go](capture/mqtt.go)): Manages MQTT connection, subscriptions, and auto-reconnect
   - **Recorder** ([capture/recorder.go](capture/recorder.go)): Message buffering and statistics tracking
   - **Writer** ([capture/writer.go](capture/writer.go)): JSONL file writing with periodic flushing
4. **models**: Data structures for captured messages with automatic binary payload detection

### Data Flow

```
MQTT Broker → MQTTClient.messageHandler (non-blocking)
                    ↓
              Recorder.msgChan (buffered channel)
                    ↓
         Recorder.processMessages (goroutine)
                    ↓
              Writer.Write (buffered I/O)
                    ↓
              JSONL output file
```

### Key Design Patterns

- **Non-blocking message handling**: Messages are sent to a buffered channel; if full, messages are dropped (logged) rather than blocking the MQTT client
- **Graceful shutdown**: Context-based cancellation with timeout ensures all buffered messages are flushed before exit
- **Automatic reconnection**: MQTT client has built-in exponential backoff for connection failures
- **Periodic flushing**: Writer flushes buffered data every N seconds (configurable) to prevent data loss

### Configuration

Configuration uses Viper with cascading priority:
1. Environment variables (prefix `MQTTCAP_`, e.g., `MQTTCAP_MQTT_BROKER`)
2. Special env vars for credentials: `MQTT_USERNAME`, `MQTT_PASSWORD`
3. YAML config file (default: `config.yaml` in current directory)
4. Hardcoded defaults in [config/config.go](config/config.go)

Key configuration sections:
- `mqtt`: Broker connection, topics, TLS settings
- `capture`: Output file, buffer size, flush interval
- `duration`: Capture duration (0=unlimited), shutdown timeout

### Message Capture

Messages are captured with full metadata in [models/message.go](models/message.go):
- Topic, payload (text or base64-encoded binary), QoS, retained/duplicate flags
- Timestamps (Unix milliseconds + ISO 8601)
- Message ID for QoS 1/2
- Capture metadata (client ID, version)

Payload format detection: UTF-8 valid = "text", otherwise base64-encoded as "binary"

## Development Notes

### Testing Requirements

When modifying code, ensure:
- All packages have corresponding `*_test.go` files
- Run `go test -v ./...` to verify changes
- Test files exist for: config, models, capture (mqtt, writer, recorder)

### Common Modifications

**Adding new configuration options**: Update the `Config` struct in [config/config.go](config/config.go) and add corresponding `viper.SetDefault()` call

**Changing message format**: Modify `CapturedMessage` struct in [models/message.go](models/message.go) and update `CaptureVersion` constant

**Adjusting buffer/flush behavior**: Configuration changes only - see `capture.buffer_size` and `capture.flush_interval_s` in config file

### Error Handling Philosophy

- Configuration errors: Fatal (exit immediately)
- MQTT connection errors: Auto-reconnect with logging
- Message write errors: Log and increment dropped counter (continue operation)
- Shutdown timeout: Log warning but complete shutdown

### Dependencies

Core dependencies:
- `github.com/eclipse/paho.mqtt.golang`: MQTT client library
- `github.com/spf13/viper`: Configuration management

Go version: 1.19+ (module declares 1.25.3 for forward compatibility)