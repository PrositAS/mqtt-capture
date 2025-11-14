package models

import (
	"encoding/base64"
	"testing"
	"time"
)

// mockMessage implements mqtt.Message interface for testing
type mockMessage struct {
	topic     string
	payload   []byte
	qos       byte
	retained  bool
	duplicate bool
	messageID uint16
}

func (m *mockMessage) Duplicate() bool        { return m.duplicate }
func (m *mockMessage) Qos() byte              { return m.qos }
func (m *mockMessage) Retained() bool         { return m.retained }
func (m *mockMessage) Topic() string          { return m.topic }
func (m *mockMessage) MessageID() uint16      { return m.messageID }
func (m *mockMessage) Payload() []byte        { return m.payload }
func (m *mockMessage) Ack()                   {}

func TestNewCapturedMessage_TextPayload(t *testing.T) {
	msg := &mockMessage{
		topic:     "test/topic",
		payload:   []byte("Hello, World!"),
		qos:       1,
		retained:  true,
		duplicate: false,
		messageID: 42,
	}

	captured := NewCapturedMessage(msg, "test-client-123")

	if captured.Topic != "test/topic" {
		t.Errorf("Expected topic 'test/topic', got '%s'", captured.Topic)
	}
	if captured.Payload != "Hello, World!" {
		t.Errorf("Expected payload 'Hello, World!', got '%s'", captured.Payload)
	}
	if captured.PayloadFormat != "text" {
		t.Errorf("Expected payload format 'text', got '%s'", captured.PayloadFormat)
	}
	if captured.QoS != 1 {
		t.Errorf("Expected QoS 1, got %d", captured.QoS)
	}
	if !captured.Retained {
		t.Error("Expected retained to be true")
	}
	if captured.Duplicate {
		t.Error("Expected duplicate to be false")
	}
	if captured.MessageID != 42 {
		t.Errorf("Expected message ID 42, got %d", captured.MessageID)
	}
	if captured.ClientID != "test-client-123" {
		t.Errorf("Expected client ID 'test-client-123', got '%s'", captured.ClientID)
	}
	if captured.CaptureVersion != CaptureVersion {
		t.Errorf("Expected capture version '%s', got '%s'", CaptureVersion, captured.CaptureVersion)
	}
}

func TestNewCapturedMessage_BinaryPayload(t *testing.T) {
	// Create binary payload with invalid UTF-8
	binaryPayload := []byte{0xFF, 0xFE, 0x00, 0x01, 0x02, 0x03}

	msg := &mockMessage{
		topic:   "binary/topic",
		payload: binaryPayload,
		qos:     0,
	}

	captured := NewCapturedMessage(msg, "binary-client")

	if captured.PayloadFormat != "binary" {
		t.Errorf("Expected payload format 'binary', got '%s'", captured.PayloadFormat)
	}

	// Verify it's base64 encoded
	decoded, err := base64.StdEncoding.DecodeString(captured.Payload)
	if err != nil {
		t.Fatalf("Failed to decode base64 payload: %v", err)
	}

	if len(decoded) != len(binaryPayload) {
		t.Errorf("Expected decoded length %d, got %d", len(binaryPayload), len(decoded))
	}

	for i, b := range binaryPayload {
		if decoded[i] != b {
			t.Errorf("Byte mismatch at index %d: expected %d, got %d", i, b, decoded[i])
		}
	}
}

func TestNewCapturedMessage_EmptyPayload(t *testing.T) {
	msg := &mockMessage{
		topic:   "empty/topic",
		payload: []byte{},
		qos:     0,
	}

	captured := NewCapturedMessage(msg, "empty-client")

	if captured.Payload != "" {
		t.Errorf("Expected empty payload, got '%s'", captured.Payload)
	}
	if captured.PayloadFormat != "text" {
		t.Errorf("Expected payload format 'text' for empty payload, got '%s'", captured.PayloadFormat)
	}
}

func TestNewCapturedMessage_JSONPayload(t *testing.T) {
	jsonPayload := []byte(`{"temperature": 22.5, "humidity": 60}`)

	msg := &mockMessage{
		topic:   "sensors/data",
		payload: jsonPayload,
		qos:     1,
	}

	captured := NewCapturedMessage(msg, "json-client")

	if captured.PayloadFormat != "text" {
		t.Errorf("Expected payload format 'text' for JSON, got '%s'", captured.PayloadFormat)
	}
	if captured.Payload != string(jsonPayload) {
		t.Errorf("Payload mismatch: expected '%s', got '%s'", string(jsonPayload), captured.Payload)
	}
}

func TestNewCapturedMessage_Timestamps(t *testing.T) {
	before := time.Now().UnixMilli()

	msg := &mockMessage{
		topic:   "timestamp/test",
		payload: []byte("test"),
		qos:     0,
	}

	captured := NewCapturedMessage(msg, "time-client")

	after := time.Now().UnixMilli()

	// Verify timestamp is within range
	if captured.TimestampUnixMs < before || captured.TimestampUnixMs > after {
		t.Errorf("Timestamp %d is outside expected range [%d, %d]",
			captured.TimestampUnixMs, before, after)
	}

	// Verify ISO timestamp is not empty
	if captured.TimestampISO == "" {
		t.Error("Expected non-empty ISO timestamp")
	}

	// Parse ISO timestamp to verify it's valid
	_, err := time.Parse(time.RFC3339Nano, captured.TimestampISO)
	if err != nil {
		t.Errorf("Invalid ISO timestamp format: %v", err)
	}
}

func TestDecodePayload_TextFormat(t *testing.T) {
	captured := &CapturedMessage{
		Payload:       "Hello, World!",
		PayloadFormat: "text",
	}

	decoded, err := captured.DecodePayload()
	if err != nil {
		t.Fatalf("DecodePayload failed: %v", err)
	}

	expected := []byte("Hello, World!")
	if string(decoded) != string(expected) {
		t.Errorf("Expected decoded payload '%s', got '%s'", string(expected), string(decoded))
	}
}

func TestDecodePayload_BinaryFormat(t *testing.T) {
	binaryData := []byte{0xFF, 0xFE, 0x00, 0x01, 0x02, 0x03}
	encoded := base64.StdEncoding.EncodeToString(binaryData)

	captured := &CapturedMessage{
		Payload:       encoded,
		PayloadFormat: "binary",
	}

	decoded, err := captured.DecodePayload()
	if err != nil {
		t.Fatalf("DecodePayload failed: %v", err)
	}

	if len(decoded) != len(binaryData) {
		t.Errorf("Expected decoded length %d, got %d", len(binaryData), len(decoded))
	}

	for i, b := range binaryData {
		if decoded[i] != b {
			t.Errorf("Byte mismatch at index %d: expected %d, got %d", i, b, decoded[i])
		}
	}
}

func TestDecodePayload_InvalidBase64(t *testing.T) {
	captured := &CapturedMessage{
		Payload:       "not-valid-base64!!!", // Invalid base64
		PayloadFormat: "binary",
	}

	_, err := captured.DecodePayload()
	if err == nil {
		t.Error("Expected error for invalid base64, got nil")
	}
}

func TestEncodePayload_ValidUTF8(t *testing.T) {
	tests := []struct {
		name    string
		payload []byte
	}{
		{"ASCII", []byte("Hello, World!")},
		{"UTF-8 Unicode", []byte("Hello, 世界! 🌍")},
		{"JSON", []byte(`{"key": "value"}`)},
		{"Empty", []byte("")},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			encoded, format := encodePayload(tt.payload)
			if format != "text" {
				t.Errorf("Expected format 'text', got '%s'", format)
			}
			if encoded != string(tt.payload) {
				t.Errorf("Expected encoded '%s', got '%s'", string(tt.payload), encoded)
			}
		})
	}
}

func TestEncodePayload_InvalidUTF8(t *testing.T) {
	tests := []struct {
		name    string
		payload []byte
	}{
		{"Invalid UTF-8", []byte{0xFF, 0xFE}},
		{"Invalid continuation", []byte{0x80, 0x81, 0x82}},
		{"Mixed invalid", []byte{0x48, 0x65, 0xFF, 0x6C, 0x6C, 0x6F}}, // "He[invalid]llo"
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			encoded, format := encodePayload(tt.payload)
			if format != "binary" {
				t.Errorf("Expected format 'binary', got '%s'", format)
			}

			// Verify it's valid base64
			decoded, err := base64.StdEncoding.DecodeString(encoded)
			if err != nil {
				t.Errorf("Invalid base64 encoding: %v", err)
			}

			// Verify decoded matches original
			if len(decoded) != len(tt.payload) {
				t.Errorf("Length mismatch: expected %d, got %d", len(tt.payload), len(decoded))
			}
		})
	}
}

func TestNewCapturedMessage_AllQoSLevels(t *testing.T) {
	tests := []struct {
		qos byte
	}{
		{0},
		{1},
		{2},
	}

	for _, tt := range tests {
		msg := &mockMessage{
			topic:   "qos/test",
			payload: []byte("test"),
			qos:     tt.qos,
		}

		captured := NewCapturedMessage(msg, "qos-client")

		if captured.QoS != tt.qos {
			t.Errorf("Expected QoS %d, got %d", tt.qos, captured.QoS)
		}
	}
}
