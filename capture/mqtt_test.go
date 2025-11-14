package capture

import (
	"io"
	"log"
	"path/filepath"
	"testing"

	"mqtt-capture/config"
)

func createMQTTTestConfig() *config.Config {
	cfg := &config.Config{}
	cfg.MQTT.Broker = "test.mosquitto.org"
	cfg.MQTT.Port = 1883
	cfg.MQTT.ClientID = "mqtt-test-client"
	cfg.MQTT.Username = ""
	cfg.MQTT.Password = ""
	cfg.MQTT.UseTLS = false
	cfg.MQTT.KeepAlive = 30
	cfg.MQTT.CleanStart = true
	cfg.MQTT.Topics = []string{"test/topic"}
	cfg.Capture.OutputFile = "/tmp/test.jsonl"
	cfg.Capture.BufferSize = 100
	cfg.Capture.FlushIntervalS = 0

	return cfg
}

func TestNewMQTTClient_Configuration(t *testing.T) {
	cfg := createMQTTTestConfig()
	logger := log.New(io.Discard, "", 0)

	tmpDir := t.TempDir()
	outputFile := filepath.Join(tmpDir, "mqtt-test.jsonl")
	cfg.Capture.OutputFile = outputFile

	writer, err := NewWriter(cfg, logger)
	if err != nil {
		t.Fatalf("Failed to create writer: %v", err)
	}
	defer writer.Close()

	recorder := NewRecorder(cfg, writer, logger)

	client, err := NewMQTTClient(cfg, recorder, logger)
	if err != nil {
		t.Fatalf("Failed to create MQTT client: %v", err)
	}

	if client == nil {
		t.Fatal("Expected non-nil MQTT client")
	}
	if client.config != cfg {
		t.Error("Client config doesn't match provided config")
	}
	if client.recorder != recorder {
		t.Error("Client recorder doesn't match provided recorder")
	}
}

func TestMQTTClient_GetBrokerURL(t *testing.T) {
	tests := []struct {
		name        string
		broker      string
		port        int
		useTLS      bool
		expectedURL string
	}{
		{
			name:        "TCP connection",
			broker:      "mqtt.example.com",
			port:        1883,
			useTLS:      false,
			expectedURL: "tcp://mqtt.example.com:1883",
		},
		{
			name:        "SSL connection",
			broker:      "mqtt.example.com",
			port:        8883,
			useTLS:      true,
			expectedURL: "ssl://mqtt.example.com:8883",
		},
		{
			name:        "Custom port",
			broker:      "192.168.1.100",
			port:        9999,
			useTLS:      false,
			expectedURL: "tcp://192.168.1.100:9999",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := createMQTTTestConfig()
			cfg.MQTT.Broker = tt.broker
			cfg.MQTT.Port = tt.port
			cfg.MQTT.UseTLS = tt.useTLS

			url := cfg.GetBrokerURL()
			if url != tt.expectedURL {
				t.Errorf("Expected URL '%s', got '%s'", tt.expectedURL, url)
			}
		})
	}
}

func TestMQTTClient_ConfigurationOptions(t *testing.T) {
	cfg := createMQTTTestConfig()
	logger := log.New(io.Discard, "", 0)

	tmpDir := t.TempDir()
	outputFile := filepath.Join(tmpDir, "mqtt-config-test.jsonl")
	cfg.Capture.OutputFile = outputFile

	writer, err := NewWriter(cfg, logger)
	if err != nil {
		t.Fatalf("Failed to create writer: %v", err)
	}
	defer writer.Close()

	recorder := NewRecorder(cfg, writer, logger)

	// Test with different configuration options
	testCases := []struct {
		name       string
		modifyFunc func(*config.Config)
	}{
		{
			name: "With authentication",
			modifyFunc: func(c *config.Config) {
				c.MQTT.Username = "testuser"
				c.MQTT.Password = "testpass"
			},
		},
		{
			name: "With TLS",
			modifyFunc: func(c *config.Config) {
				c.MQTT.UseTLS = true
			},
		},
		{
			name: "With custom keep-alive",
			modifyFunc: func(c *config.Config) {
				c.MQTT.KeepAlive = 60
			},
		},
		{
			name: "With multiple topics",
			modifyFunc: func(c *config.Config) {
				c.MQTT.Topics = []string{"topic1", "topic2", "topic3"}
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			testCfg := createMQTTTestConfig()
			testCfg.Capture.OutputFile = outputFile
			tc.modifyFunc(testCfg)

			client, err := NewMQTTClient(testCfg, recorder, logger)
			if err != nil {
				t.Fatalf("Failed to create MQTT client with %s: %v", tc.name, err)
			}

			if client == nil {
				t.Fatalf("Expected non-nil client for %s", tc.name)
			}
		})
	}
}

func TestMQTTClient_Disconnect(t *testing.T) {
	cfg := createMQTTTestConfig()
	logger := log.New(io.Discard, "", 0)

	tmpDir := t.TempDir()
	outputFile := filepath.Join(tmpDir, "mqtt-disconnect-test.jsonl")
	cfg.Capture.OutputFile = outputFile

	writer, err := NewWriter(cfg, logger)
	if err != nil {
		t.Fatalf("Failed to create writer: %v", err)
	}
	defer writer.Close()

	recorder := NewRecorder(cfg, writer, logger)

	client, err := NewMQTTClient(cfg, recorder, logger)
	if err != nil {
		t.Fatalf("Failed to create MQTT client: %v", err)
	}

	// Test disconnect without connection (should not panic)
	client.Disconnect()
}

func TestMQTTClient_MessageHandlerNonBlocking(t *testing.T) {
	cfg := createMQTTTestConfig()
	cfg.Capture.BufferSize = 5 // Small buffer to test non-blocking
	logger := log.New(io.Discard, "", 0)

	tmpDir := t.TempDir()
	outputFile := filepath.Join(tmpDir, "mqtt-handler-test.jsonl")
	cfg.Capture.OutputFile = outputFile

	writer, err := NewWriter(cfg, logger)
	if err != nil {
		t.Fatalf("Failed to create writer: %v", err)
	}
	defer writer.Close()

	recorder := NewRecorder(cfg, writer, logger)

	client, err := NewMQTTClient(cfg, recorder, logger)
	if err != nil {
		t.Fatalf("Failed to create MQTT client: %v", err)
	}

	// Create mock messages to fill the buffer
	for i := 0; i < 10; i++ {
		msg := &mockMQTTMessage{
			topic:   "test/handler",
			payload: []byte("test"),
			qos:     0,
		}

		// The message handler should not block even when buffer is full
		// It should drop messages instead
		client.messageHandler(nil, msg)
	}

	// If we get here without hanging, the test passes
	// The handler is non-blocking
}

func TestMQTTClient_MultipleTopicSubscription(t *testing.T) {
	cfg := createMQTTTestConfig()
	cfg.MQTT.Topics = []string{
		"sensors/temperature",
		"sensors/humidity",
		"devices/+/status",
		"#",
	}
	logger := log.New(io.Discard, "", 0)

	tmpDir := t.TempDir()
	outputFile := filepath.Join(tmpDir, "mqtt-topics-test.jsonl")
	cfg.Capture.OutputFile = outputFile

	writer, err := NewWriter(cfg, logger)
	if err != nil {
		t.Fatalf("Failed to create writer: %v", err)
	}
	defer writer.Close()

	recorder := NewRecorder(cfg, writer, logger)

	client, err := NewMQTTClient(cfg, recorder, logger)
	if err != nil {
		t.Fatalf("Failed to create MQTT client: %v", err)
	}

	if client == nil {
		t.Fatal("Expected non-nil MQTT client")
	}

	// Verify topics are stored in config
	if len(client.config.MQTT.Topics) != 4 {
		t.Errorf("Expected 4 topics, got %d", len(client.config.MQTT.Topics))
	}
}

func TestMQTTClient_TLSConfiguration(t *testing.T) {
	tests := []struct {
		name       string
		useTLS     bool
		skipVerify bool
	}{
		{"No TLS", false, false},
		{"TLS with verify", true, false},
		{"TLS skip verify", true, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := createMQTTTestConfig()
			cfg.MQTT.UseTLS = tt.useTLS
			cfg.MQTT.SkipVerify = tt.skipVerify

			logger := log.New(io.Discard, "", 0)

			tmpDir := t.TempDir()
			outputFile := filepath.Join(tmpDir, "tls-test.jsonl")
			cfg.Capture.OutputFile = outputFile

			writer, err := NewWriter(cfg, logger)
			if err != nil {
				t.Fatalf("Failed to create writer: %v", err)
			}
			defer writer.Close()

			recorder := NewRecorder(cfg, writer, logger)

			client, err := NewMQTTClient(cfg, recorder, logger)
			if err != nil {
				t.Fatalf("Failed to create client for %s: %v", tt.name, err)
			}

			if client == nil {
				t.Fatalf("Expected non-nil client for %s", tt.name)
			}
		})
	}
}

func TestMQTTClient_ClientIDConfiguration(t *testing.T) {
	tests := []struct {
		name     string
		clientID string
	}{
		{"Short ID", "client1"},
		{"Long ID", "very-long-client-identifier-with-many-characters"},
		{"UUID-like ID", "mqtt-capture-12345678-1234-1234-1234-123456789012"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := createMQTTTestConfig()
			cfg.MQTT.ClientID = tt.clientID

			logger := log.New(io.Discard, "", 0)

			tmpDir := t.TempDir()
			outputFile := filepath.Join(tmpDir, "clientid-test.jsonl")
			cfg.Capture.OutputFile = outputFile

			writer, err := NewWriter(cfg, logger)
			if err != nil {
				t.Fatalf("Failed to create writer: %v", err)
			}
			defer writer.Close()

			recorder := NewRecorder(cfg, writer, logger)

			client, err := NewMQTTClient(cfg, recorder, logger)
			if err != nil {
				t.Fatalf("Failed to create client with ID '%s': %v", tt.clientID, err)
			}

			if client.config.MQTT.ClientID != tt.clientID {
				t.Errorf("Expected client ID '%s', got '%s'", tt.clientID, client.config.MQTT.ClientID)
			}
		})
	}
}
