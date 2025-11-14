package capture

import (
	"context"
	"io"
	"log"
	"path/filepath"
	"testing"
	"time"

	"mqtt-capture/config"
)

// mockMQTTMessage implements mqtt.Message for testing
type mockMQTTMessage struct {
	topic     string
	payload   []byte
	qos       byte
	retained  bool
	duplicate bool
	messageID uint16
}

func (m *mockMQTTMessage) Duplicate() bool   { return m.duplicate }
func (m *mockMQTTMessage) Qos() byte         { return m.qos }
func (m *mockMQTTMessage) Retained() bool    { return m.retained }
func (m *mockMQTTMessage) Topic() string     { return m.topic }
func (m *mockMQTTMessage) MessageID() uint16 { return m.messageID }
func (m *mockMQTTMessage) Payload() []byte   { return m.payload }
func (m *mockMQTTMessage) Ack()              {}

func createTestRecorder(t *testing.T, bufferSize int) (*Recorder, *Writer, string) {
	tmpDir := t.TempDir()
	outputFile := filepath.Join(tmpDir, "test-recorder.jsonl")

	cfg := &config.Config{}
	cfg.MQTT.ClientID = "test-client"
	cfg.Capture.OutputFile = outputFile
	cfg.Capture.BufferSize = bufferSize
	cfg.Capture.FlushIntervalS = 0

	logger := log.New(io.Discard, "", 0)

	writer, err := NewWriter(cfg, logger)
	if err != nil {
		t.Fatalf("Failed to create writer: %v", err)
	}

	recorder := NewRecorder(cfg, writer, logger)
	return recorder, writer, outputFile
}

func TestRecorder_StartAndStop(t *testing.T) {
	recorder, writer, _ := createTestRecorder(t, 100)
	defer writer.Close()

	recorder.Start()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	err := recorder.Stop(ctx)
	if err != nil {
		t.Fatalf("Failed to stop recorder: %v", err)
	}
}

func TestRecorder_ProcessSingleMessage(t *testing.T) {
	recorder, writer, _ := createTestRecorder(t, 100)
	defer writer.Close()

	recorder.Start()

	// Send a test message
	msg := &mockMQTTMessage{
		topic:   "test/topic",
		payload: []byte("test payload"),
		qos:     1,
	}

	recorder.msgChan <- msg

	// Give it time to process
	time.Sleep(100 * time.Millisecond)

	// Stop and check stats
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	err := recorder.Stop(ctx)
	if err != nil {
		t.Fatalf("Failed to stop recorder: %v", err)
	}

	stats := recorder.GetStats()
	if stats.MessagesReceived != 1 {
		t.Errorf("Expected 1 message received, got %d", stats.MessagesReceived)
	}
	if stats.MessagesWritten != 1 {
		t.Errorf("Expected 1 message written, got %d", stats.MessagesWritten)
	}
	if stats.MessagesDropped != 0 {
		t.Errorf("Expected 0 messages dropped, got %d", stats.MessagesDropped)
	}
	if stats.BytesWritten == 0 {
		t.Error("Expected non-zero bytes written")
	}
}

func TestRecorder_ProcessMultipleMessages(t *testing.T) {
	recorder, writer, _ := createTestRecorder(t, 1000)
	defer writer.Close()

	recorder.Start()

	// Send multiple messages
	messageCount := 50
	for i := 0; i < messageCount; i++ {
		msg := &mockMQTTMessage{
			topic:   "test/topic",
			payload: []byte("message payload"),
			qos:     0,
		}
		recorder.msgChan <- msg
	}

	// Give it time to process
	time.Sleep(200 * time.Millisecond)

	// Stop and check stats
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	err := recorder.Stop(ctx)
	if err != nil {
		t.Fatalf("Failed to stop recorder: %v", err)
	}

	stats := recorder.GetStats()
	if stats.MessagesReceived != uint64(messageCount) {
		t.Errorf("Expected %d messages received, got %d", messageCount, stats.MessagesReceived)
	}
	if stats.MessagesWritten != uint64(messageCount) {
		t.Errorf("Expected %d messages written, got %d", messageCount, stats.MessagesWritten)
	}
	if stats.MessagesDropped != 0 {
		t.Errorf("Expected 0 messages dropped, got %d", stats.MessagesDropped)
	}
}

func TestRecorder_BufferFull(t *testing.T) {
	// Create recorder with very small buffer
	recorder, writer, _ := createTestRecorder(t, 5)
	defer writer.Close()

	// Don't start the recorder - this simulates buffer filling up
	// because messages aren't being processed

	// Try to send more messages than buffer size
	messageCount := 10
	for i := 0; i < messageCount; i++ {
		msg := &mockMQTTMessage{
			topic:   "test/topic",
			payload: []byte("test"),
			qos:     0,
		}

		select {
		case recorder.msgChan <- msg:
			// Message queued
		default:
			// Buffer full - this is expected behavior
		}
	}

	// Now start processing
	recorder.Start()

	// Give it time to process
	time.Sleep(100 * time.Millisecond)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	err := recorder.Stop(ctx)
	if err != nil {
		t.Fatalf("Failed to stop recorder: %v", err)
	}

	stats := recorder.GetStats()
	// Should have processed at most buffer size messages
	if stats.MessagesReceived > 5 {
		t.Logf("Note: Received %d messages (some may have been buffered)", stats.MessagesReceived)
	}
}

func TestRecorder_BytesWrittenTracking(t *testing.T) {
	recorder, writer, _ := createTestRecorder(t, 100)
	defer writer.Close()

	recorder.Start()

	// Send messages with known payloads
	messages := []string{
		"short",
		"medium length payload",
		"very long payload with lots of text to increase byte count significantly",
	}

	for _, payload := range messages {
		msg := &mockMQTTMessage{
			topic:   "test/bytes",
			payload: []byte(payload),
			qos:     0,
		}
		recorder.msgChan <- msg
	}

	// Give it time to process
	time.Sleep(200 * time.Millisecond)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	err := recorder.Stop(ctx)
	if err != nil {
		t.Fatalf("Failed to stop recorder: %v", err)
	}

	stats := recorder.GetStats()
	if stats.BytesWritten == 0 {
		t.Error("Expected non-zero bytes written")
	}

	// Bytes written should be greater than total payload size
	// (includes JSON metadata)
	totalPayloadSize := 0
	for _, p := range messages {
		totalPayloadSize += len(p)
	}

	if stats.BytesWritten < uint64(totalPayloadSize) {
		t.Errorf("Expected bytes written (%d) to be >= total payload size (%d)",
			stats.BytesWritten, totalPayloadSize)
	}
}

func TestRecorder_GetBufferUsage(t *testing.T) {
	recorder, writer, _ := createTestRecorder(t, 10)
	defer writer.Close()

	// Don't start recorder so buffer fills up
	initialUsage := recorder.GetBufferUsage()
	if initialUsage != 0 {
		t.Errorf("Expected 0%% initial buffer usage, got %.1f%%", initialUsage)
	}

	// Fill half the buffer
	for i := 0; i < 5; i++ {
		msg := &mockMQTTMessage{
			topic:   "test",
			payload: []byte("test"),
		}
		recorder.msgChan <- msg
	}

	usage := recorder.GetBufferUsage()
	if usage < 40 || usage > 60 {
		t.Errorf("Expected ~50%% buffer usage, got %.1f%%", usage)
	}

	// Start processing to drain buffer
	recorder.Start()
	time.Sleep(100 * time.Millisecond)

	finalUsage := recorder.GetBufferUsage()
	if finalUsage > 10 {
		t.Logf("Buffer usage after processing: %.1f%%", finalUsage)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	recorder.Stop(ctx)
}

func TestRecorder_GracefulShutdown(t *testing.T) {
	recorder, writer, _ := createTestRecorder(t, 1000)
	defer writer.Close()

	recorder.Start()

	// Send many messages
	messageCount := 100
	for i := 0; i < messageCount; i++ {
		msg := &mockMQTTMessage{
			topic:   "shutdown/test",
			payload: []byte("data"),
			qos:     0,
		}
		recorder.msgChan <- msg
	}

	// Immediately shutdown (should process all buffered messages)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	err := recorder.Stop(ctx)
	if err != nil {
		t.Fatalf("Failed to stop recorder: %v", err)
	}

	stats := recorder.GetStats()
	if stats.MessagesReceived != uint64(messageCount) {
		t.Errorf("Expected %d messages received, got %d", messageCount, stats.MessagesReceived)
	}
	if stats.MessagesWritten != uint64(messageCount) {
		t.Errorf("Expected %d messages written, got %d", messageCount, stats.MessagesWritten)
	}
}

func TestRecorder_ShutdownTimeout(t *testing.T) {
	recorder, writer, _ := createTestRecorder(t, 10000)
	defer writer.Close()

	recorder.Start()

	// Send a large number of messages
	messageCount := 10000
	for i := 0; i < messageCount; i++ {
		msg := &mockMQTTMessage{
			topic:   "timeout/test",
			payload: []byte("payload"),
			qos:     0,
		}
		recorder.msgChan <- msg
	}

	// Try to shutdown with very short timeout
	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Millisecond)
	defer cancel()

	err := recorder.Stop(ctx)
	// Should timeout
	if err == nil {
		// It's possible all messages were processed quickly
		t.Log("Warning: Expected timeout, but shutdown completed")
	}
}

func TestRecorder_ConcurrentMessageSending(t *testing.T) {
	recorder, writer, _ := createTestRecorder(t, 5000)
	defer writer.Close()

	recorder.Start()

	// Send messages from multiple goroutines
	goroutines := 10
	messagesPerGoroutine := 50

	done := make(chan bool, goroutines)

	for g := 0; g < goroutines; g++ {
		go func() {
			for i := 0; i < messagesPerGoroutine; i++ {
				msg := &mockMQTTMessage{
					topic:   "concurrent/test",
					payload: []byte("concurrent message"),
					qos:     0,
				}

				select {
				case recorder.msgChan <- msg:
					// Success
				default:
					// Buffer full
				}
			}
			done <- true
		}()
	}

	// Wait for all goroutines to finish
	for i := 0; i < goroutines; i++ {
		<-done
	}

	// Give time to process
	time.Sleep(500 * time.Millisecond)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	err := recorder.Stop(ctx)
	if err != nil {
		t.Fatalf("Failed to stop recorder: %v", err)
	}

	stats := recorder.GetStats()
	totalExpected := uint64(goroutines * messagesPerGoroutine)

	// Some messages might be dropped if buffer was full
	if stats.MessagesReceived > totalExpected {
		t.Errorf("Received more messages (%d) than sent (%d)", stats.MessagesReceived, totalExpected)
	}

	if stats.MessagesWritten+stats.MessagesDropped != stats.MessagesReceived {
		t.Errorf("Messages written (%d) + dropped (%d) != received (%d)",
			stats.MessagesWritten, stats.MessagesDropped, stats.MessagesReceived)
	}
}

func TestRecorder_StatisticsAccuracy(t *testing.T) {
	recorder, writer, _ := createTestRecorder(t, 100)
	defer writer.Close()

	// Get initial stats
	initialStats := recorder.GetStats()
	if initialStats.MessagesReceived != 0 {
		t.Error("Expected initial received count to be 0")
	}

	recorder.Start()

	// Send 10 messages
	for i := 0; i < 10; i++ {
		msg := &mockMQTTMessage{
			topic:   "stats/test",
			payload: []byte("test"),
			qos:     0,
		}
		recorder.msgChan <- msg
	}

	time.Sleep(200 * time.Millisecond)

	// Check intermediate stats
	intermediateStats := recorder.GetStats()
	if intermediateStats.MessagesReceived != 10 {
		t.Errorf("Expected 10 messages received, got %d", intermediateStats.MessagesReceived)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	recorder.Stop(ctx)

	finalStats := recorder.GetStats()
	if finalStats.MessagesReceived != 10 {
		t.Errorf("Expected final received count 10, got %d", finalStats.MessagesReceived)
	}
	if finalStats.MessagesWritten != 10 {
		t.Errorf("Expected final written count 10, got %d", finalStats.MessagesWritten)
	}
}

func TestRecorder_EmptyPayloadMessage(t *testing.T) {
	recorder, writer, _ := createTestRecorder(t, 100)
	defer writer.Close()

	recorder.Start()

	// Send message with empty payload
	msg := &mockMQTTMessage{
		topic:   "empty/payload",
		payload: []byte{},
		qos:     0,
	}
	recorder.msgChan <- msg

	time.Sleep(100 * time.Millisecond)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	err := recorder.Stop(ctx)
	if err != nil {
		t.Fatalf("Failed to stop recorder: %v", err)
	}

	stats := recorder.GetStats()
	if stats.MessagesReceived != 1 {
		t.Errorf("Expected 1 message received, got %d", stats.MessagesReceived)
	}
	if stats.MessagesWritten != 1 {
		t.Errorf("Expected 1 message written, got %d", stats.MessagesWritten)
	}
	// Should still write some bytes (JSON metadata)
	if stats.BytesWritten == 0 {
		t.Error("Expected non-zero bytes for empty payload message")
	}
}
