package models

import (
	"encoding/base64"
	"time"
	"unicode/utf8"

	mqtt "github.com/eclipse/paho.mqtt.golang"
)

const CaptureVersion = "1.0"

// CapturedMessage represents a captured MQTT message with metadata
type CapturedMessage struct {
	// Core MQTT metadata
	Topic         string `json:"topic"`
	Payload       string `json:"payload"`
	PayloadFormat string `json:"payload_format"` // "text" or "binary"

	// Timing information
	TimestampUnixMs int64  `json:"timestamp_unix_ms"`
	TimestampISO    string `json:"timestamp_iso"`

	// QoS and delivery guarantees
	QoS       byte `json:"qos"`
	Retained  bool `json:"retained"`
	Duplicate bool `json:"duplicate"`

	// Message ID (for QoS 1 and 2)
	MessageID uint16 `json:"message_id,omitempty"`

	// Capture metadata
	ClientID       string `json:"client_id"`
	CaptureVersion string `json:"capture_version"`

	// Optional processing metrics
	ReceiveTimeUnixMs int64 `json:"receive_time_unix_ms,omitempty"`
	ProcessingMs      int64 `json:"processing_ms,omitempty"`
}

// NewCapturedMessage creates a CapturedMessage from an MQTT message
func NewCapturedMessage(msg mqtt.Message, clientID string) *CapturedMessage {
	now := time.Now()
	payload := msg.Payload()

	// Determine if payload is text or binary
	payloadStr, payloadFormat := encodePayload(payload)

	captured := &CapturedMessage{
		Topic:           msg.Topic(),
		Payload:         payloadStr,
		PayloadFormat:   payloadFormat,
		TimestampUnixMs: now.UnixMilli(),
		TimestampISO:    now.UTC().Format(time.RFC3339Nano),
		QoS:             msg.Qos(),
		Retained:        msg.Retained(),
		Duplicate:       msg.Duplicate(),
		MessageID:       msg.MessageID(),
		ClientID:        clientID,
		CaptureVersion:  CaptureVersion,
	}

	return captured
}

// encodePayload determines if the payload is text or binary and encodes appropriately
func encodePayload(payload []byte) (string, string) {
	// Check if payload is valid UTF-8
	if utf8.Valid(payload) {
		return string(payload), "text"
	}

	// If not valid UTF-8, encode as base64
	return base64.StdEncoding.EncodeToString(payload), "binary"
}

// DecodePayload decodes the payload based on its format
func (m *CapturedMessage) DecodePayload() ([]byte, error) {
	if m.PayloadFormat == "text" {
		return []byte(m.Payload), nil
	}

	// Decode base64
	return base64.StdEncoding.DecodeString(m.Payload)
}
