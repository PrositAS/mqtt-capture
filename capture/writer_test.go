package capture

import (
	"encoding/json"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mqtt-capture/config"
	"mqtt-capture/models"
)

func createTestConfig(outputFile string) *config.Config {
	cfg := &config.Config{}
	cfg.Capture.OutputFile = outputFile
	cfg.Capture.FlushIntervalS = 0 // Disable periodic flushing for tests
	return cfg
}

func createTestMessage(topic string, payload string) *models.CapturedMessage {
	return &models.CapturedMessage{
		Topic:          topic,
		Payload:        payload,
		PayloadFormat:  "text",
		TimestampUnixMs: time.Now().UnixMilli(),
		TimestampISO:   time.Now().UTC().Format(time.RFC3339Nano),
		QoS:            1,
		Retained:       false,
		Duplicate:      false,
		ClientID:       "test-client",
		CaptureVersion: models.CaptureVersion,
	}
}

func TestWriter_WriteAndClose(t *testing.T) {
	tmpDir := t.TempDir()
	outputFile := filepath.Join(tmpDir, "test-output.jsonl")

	cfg := createTestConfig(outputFile)
	logger := log.New(io.Discard, "", 0)

	writer, err := NewWriter(cfg, logger)
	if err != nil {
		t.Fatalf("Failed to create writer: %v", err)
	}

	// Write a test message
	msg := createTestMessage("test/topic", "Hello, World!")
	bytesWritten, err := writer.Write(msg)
	if err != nil {
		t.Fatalf("Failed to write message: %v", err)
	}

	if bytesWritten == 0 {
		t.Error("Expected non-zero bytes written")
	}

	// Close writer
	if err := writer.Close(); err != nil {
		t.Fatalf("Failed to close writer: %v", err)
	}

	// Verify file exists and contains data
	data, err := os.ReadFile(outputFile)
	if err != nil {
		t.Fatalf("Failed to read output file: %v", err)
	}

	if len(data) == 0 {
		t.Error("Expected non-empty output file")
	}

	// Verify JSON format
	var decoded models.CapturedMessage
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 1 {
		t.Errorf("Expected 1 line, got %d", len(lines))
	}

	if err := json.Unmarshal([]byte(lines[0]), &decoded); err != nil {
		t.Fatalf("Failed to decode JSON: %v", err)
	}

	if decoded.Topic != "test/topic" {
		t.Errorf("Expected topic 'test/topic', got '%s'", decoded.Topic)
	}
	if decoded.Payload != "Hello, World!" {
		t.Errorf("Expected payload 'Hello, World!', got '%s'", decoded.Payload)
	}
}

func TestWriter_MultipleMessages(t *testing.T) {
	tmpDir := t.TempDir()
	outputFile := filepath.Join(tmpDir, "multi-message.jsonl")

	cfg := createTestConfig(outputFile)
	logger := log.New(io.Discard, "", 0)

	writer, err := NewWriter(cfg, logger)
	if err != nil {
		t.Fatalf("Failed to create writer: %v", err)
	}
	defer writer.Close()

	// Write multiple messages
	messages := []struct {
		topic   string
		payload string
	}{
		{"topic1", "message1"},
		{"topic2", "message2"},
		{"topic3", "message3"},
	}

	totalBytes := 0
	for _, m := range messages {
		msg := createTestMessage(m.topic, m.payload)
		bytesWritten, err := writer.Write(msg)
		if err != nil {
			t.Fatalf("Failed to write message: %v", err)
		}
		totalBytes += bytesWritten
	}

	if totalBytes == 0 {
		t.Error("Expected non-zero total bytes written")
	}

	// Flush and close
	if err := writer.Flush(); err != nil {
		t.Fatalf("Failed to flush: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("Failed to close: %v", err)
	}

	// Verify all messages were written
	data, err := os.ReadFile(outputFile)
	if err != nil {
		t.Fatalf("Failed to read output file: %v", err)
	}

	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != len(messages) {
		t.Errorf("Expected %d lines, got %d", len(messages), len(lines))
	}

	// Verify each message
	for i, line := range lines {
		var decoded models.CapturedMessage
		if err := json.Unmarshal([]byte(line), &decoded); err != nil {
			t.Fatalf("Failed to decode line %d: %v", i, err)
		}

		if decoded.Topic != messages[i].topic {
			t.Errorf("Line %d: expected topic '%s', got '%s'", i, messages[i].topic, decoded.Topic)
		}
		if decoded.Payload != messages[i].payload {
			t.Errorf("Line %d: expected payload '%s', got '%s'", i, messages[i].payload, decoded.Payload)
		}
	}
}

func TestWriter_ByteCountAccuracy(t *testing.T) {
	tmpDir := t.TempDir()
	outputFile := filepath.Join(tmpDir, "byte-count.jsonl")

	cfg := createTestConfig(outputFile)
	logger := log.New(io.Discard, "", 0)

	writer, err := NewWriter(cfg, logger)
	if err != nil {
		t.Fatalf("Failed to create writer: %v", err)
	}
	defer writer.Close()

	msg := createTestMessage("test", "payload")
	bytesWritten, err := writer.Write(msg)
	if err != nil {
		t.Fatalf("Failed to write: %v", err)
	}

	// Flush to ensure data is written
	if err := writer.Flush(); err != nil {
		t.Fatalf("Failed to flush: %v", err)
	}

	// Get actual file size
	fileSize, err := writer.GetFileSize()
	if err != nil {
		t.Fatalf("Failed to get file size: %v", err)
	}

	// Bytes written should match file size for single message
	if int64(bytesWritten) != fileSize {
		t.Errorf("Bytes written (%d) doesn't match file size (%d)", bytesWritten, fileSize)
	}
}

func TestWriter_Flush(t *testing.T) {
	tmpDir := t.TempDir()
	outputFile := filepath.Join(tmpDir, "flush-test.jsonl")

	cfg := createTestConfig(outputFile)
	logger := log.New(io.Discard, "", 0)

	writer, err := NewWriter(cfg, logger)
	if err != nil {
		t.Fatalf("Failed to create writer: %v", err)
	}
	defer writer.Close()

	// Write a message but don't close
	msg := createTestMessage("flush/test", "data")
	_, err = writer.Write(msg)
	if err != nil {
		t.Fatalf("Failed to write: %v", err)
	}

	// Explicitly flush
	if err := writer.Flush(); err != nil {
		t.Fatalf("Failed to flush: %v", err)
	}

	// Verify data is accessible
	fileSize, err := writer.GetFileSize()
	if err != nil {
		t.Fatalf("Failed to get file size: %v", err)
	}

	if fileSize == 0 {
		t.Error("Expected non-zero file size after flush")
	}
}

func TestWriter_AppendToExistingFile(t *testing.T) {
	tmpDir := t.TempDir()
	outputFile := filepath.Join(tmpDir, "append-test.jsonl")

	// Write first message
	{
		cfg := createTestConfig(outputFile)
		logger := log.New(io.Discard, "", 0)

		writer, err := NewWriter(cfg, logger)
		if err != nil {
			t.Fatalf("Failed to create writer: %v", err)
		}

		msg := createTestMessage("first", "message1")
		_, err = writer.Write(msg)
		if err != nil {
			t.Fatalf("Failed to write: %v", err)
		}

		if err := writer.Close(); err != nil {
			t.Fatalf("Failed to close: %v", err)
		}
	}

	// Append second message
	{
		cfg := createTestConfig(outputFile)
		logger := log.New(io.Discard, "", 0)

		writer, err := NewWriter(cfg, logger)
		if err != nil {
			t.Fatalf("Failed to create writer: %v", err)
		}

		msg := createTestMessage("second", "message2")
		_, err = writer.Write(msg)
		if err != nil {
			t.Fatalf("Failed to write: %v", err)
		}

		if err := writer.Close(); err != nil {
			t.Fatalf("Failed to close: %v", err)
		}
	}

	// Verify both messages exist
	data, err := os.ReadFile(outputFile)
	if err != nil {
		t.Fatalf("Failed to read output file: %v", err)
	}

	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 2 {
		t.Errorf("Expected 2 lines, got %d", len(lines))
	}
}

func TestWriter_PeriodicFlush(t *testing.T) {
	tmpDir := t.TempDir()
	outputFile := filepath.Join(tmpDir, "periodic-flush.jsonl")

	cfg := createTestConfig(outputFile)
	cfg.Capture.FlushIntervalS = 1 // 1 second flush interval
	logger := log.New(io.Discard, "", 0)

	writer, err := NewWriter(cfg, logger)
	if err != nil {
		t.Fatalf("Failed to create writer: %v", err)
	}
	defer writer.Close()

	// Write a message
	msg := createTestMessage("periodic", "test")
	_, err = writer.Write(msg)
	if err != nil {
		t.Fatalf("Failed to write: %v", err)
	}

	// Wait for periodic flush
	time.Sleep(1500 * time.Millisecond)

	// Check file size without explicit flush
	fileSize, err := writer.GetFileSize()
	if err != nil {
		t.Fatalf("Failed to get file size: %v", err)
	}

	if fileSize == 0 {
		t.Error("Expected non-zero file size after periodic flush")
	}
}

func TestWriter_InvalidDirectory(t *testing.T) {
	outputFile := "/nonexistent/directory/file.jsonl"

	cfg := createTestConfig(outputFile)
	logger := log.New(io.Discard, "", 0)

	_, err := NewWriter(cfg, logger)
	if err == nil {
		t.Error("Expected error when creating writer with invalid directory")
	}
}

func TestWriter_EmptyMessage(t *testing.T) {
	tmpDir := t.TempDir()
	outputFile := filepath.Join(tmpDir, "empty-message.jsonl")

	cfg := createTestConfig(outputFile)
	logger := log.New(io.Discard, "", 0)

	writer, err := NewWriter(cfg, logger)
	if err != nil {
		t.Fatalf("Failed to create writer: %v", err)
	}
	defer writer.Close()

	// Write message with empty payload
	msg := createTestMessage("empty/topic", "")
	bytesWritten, err := writer.Write(msg)
	if err != nil {
		t.Fatalf("Failed to write empty message: %v", err)
	}

	if bytesWritten == 0 {
		t.Error("Expected non-zero bytes written for empty message (JSON metadata)")
	}
}

func TestWriter_LargePayload(t *testing.T) {
	tmpDir := t.TempDir()
	outputFile := filepath.Join(tmpDir, "large-payload.jsonl")

	cfg := createTestConfig(outputFile)
	logger := log.New(io.Discard, "", 0)

	writer, err := NewWriter(cfg, logger)
	if err != nil {
		t.Fatalf("Failed to create writer: %v", err)
	}
	defer writer.Close()

	// Create large payload (1MB)
	largePayload := strings.Repeat("A", 1024*1024)
	msg := createTestMessage("large/topic", largePayload)

	bytesWritten, err := writer.Write(msg)
	if err != nil {
		t.Fatalf("Failed to write large message: %v", err)
	}

	if bytesWritten < len(largePayload) {
		t.Error("Expected bytes written to be at least payload size")
	}

	// Verify flush works with large data
	if err := writer.Flush(); err != nil {
		t.Fatalf("Failed to flush large message: %v", err)
	}
}
