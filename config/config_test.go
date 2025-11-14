package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadConfig_ValidFile(t *testing.T) {
	// Create a temporary config file
	tmpDir := t.TempDir()
	configFile := filepath.Join(tmpDir, "test-config.yaml")

	configContent := `
mqtt:
  broker: "test.mqtt.broker"
  port: 1883
  client_id: "test-client"
  username: "testuser"
  password: "testpass"
  topics:
    - "test/topic"

capture:
  output_file: "/tmp/test.jsonl"
  buffer_size: 1000
`

	if err := os.WriteFile(configFile, []byte(configContent), 0644); err != nil {
		t.Fatalf("Failed to create test config file: %v", err)
	}

	cfg, err := LoadConfig(configFile)
	if err != nil {
		t.Fatalf("LoadConfig failed: %v", err)
	}

	// Verify loaded values
	if cfg.MQTT.Broker != "test.mqtt.broker" {
		t.Errorf("Expected broker 'test.mqtt.broker', got '%s'", cfg.MQTT.Broker)
	}
	if cfg.MQTT.Port != 1883 {
		t.Errorf("Expected port 1883, got %d", cfg.MQTT.Port)
	}
	if cfg.MQTT.ClientID != "test-client" {
		t.Errorf("Expected client_id 'test-client', got '%s'", cfg.MQTT.ClientID)
	}
	if cfg.MQTT.Username != "testuser" {
		t.Errorf("Expected username 'testuser', got '%s'", cfg.MQTT.Username)
	}
	if cfg.Capture.OutputFile != "/tmp/test.jsonl" {
		t.Errorf("Expected output_file '/tmp/test.jsonl', got '%s'", cfg.Capture.OutputFile)
	}
	if cfg.Capture.BufferSize != 1000 {
		t.Errorf("Expected buffer_size 1000, got %d", cfg.Capture.BufferSize)
	}
}

func TestLoadConfig_DirectoryPath(t *testing.T) {
	tmpDir := t.TempDir()
	configFile := filepath.Join(tmpDir, "config.yaml")

	configContent := `
mqtt:
  broker: "dir.test.broker"
  port: 8883

capture:
  output_file: "/tmp/dir-test.jsonl"
`

	if err := os.WriteFile(configFile, []byte(configContent), 0644); err != nil {
		t.Fatalf("Failed to create config file: %v", err)
	}

	cfg, err := LoadConfig(tmpDir)
	if err != nil {
		t.Fatalf("LoadConfig with directory failed: %v", err)
	}

	if cfg.MQTT.Broker != "dir.test.broker" {
		t.Errorf("Expected broker 'dir.test.broker', got '%s'", cfg.MQTT.Broker)
	}
}

func TestLoadConfig_Defaults(t *testing.T) {
	tmpDir := t.TempDir()
	configFile := filepath.Join(tmpDir, "minimal-config.yaml")

	// Minimal config with only required fields
	configContent := `
mqtt:
  broker: "minimal.broker"

capture:
  output_file: "/tmp/minimal.jsonl"
`

	if err := os.WriteFile(configFile, []byte(configContent), 0644); err != nil {
		t.Fatalf("Failed to create config file: %v", err)
	}

	cfg, err := LoadConfig(configFile)
	if err != nil {
		t.Fatalf("LoadConfig failed: %v", err)
	}

	// Check defaults
	if cfg.MQTT.Port != 1883 {
		t.Errorf("Expected default port 1883, got %d", cfg.MQTT.Port)
	}
	if cfg.MQTT.KeepAlive != 30 {
		t.Errorf("Expected default keep_alive 30, got %d", cfg.MQTT.KeepAlive)
	}
	if cfg.Capture.BufferSize != 5000 {
		t.Errorf("Expected default buffer_size 5000, got %d", cfg.Capture.BufferSize)
	}
	if cfg.Capture.FlushIntervalS != 5 {
		t.Errorf("Expected default flush_interval_s 5, got %d", cfg.Capture.FlushIntervalS)
	}
	if cfg.Duration.ShutdownTimeout != 30 {
		t.Errorf("Expected default shutdown_timeout_s 30, got %d", cfg.Duration.ShutdownTimeout)
	}
	if len(cfg.MQTT.Topics) != 1 || cfg.MQTT.Topics[0] != "#" {
		t.Errorf("Expected default topics ['#'], got %v", cfg.MQTT.Topics)
	}
}

func TestLoadConfig_EnvVarOverride(t *testing.T) {
	tmpDir := t.TempDir()
	configFile := filepath.Join(tmpDir, "env-test.yaml")

	configContent := `
mqtt:
  broker: "env.test.broker"

capture:
  output_file: "/tmp/env-test.jsonl"
`

	if err := os.WriteFile(configFile, []byte(configContent), 0644); err != nil {
		t.Fatalf("Failed to create config file: %v", err)
	}

	// Set environment variables
	os.Setenv("MQTT_USERNAME", "env-user")
	os.Setenv("MQTT_PASSWORD", "env-pass")
	defer os.Unsetenv("MQTT_USERNAME")
	defer os.Unsetenv("MQTT_PASSWORD")

	cfg, err := LoadConfig(configFile)
	if err != nil {
		t.Fatalf("LoadConfig failed: %v", err)
	}

	if cfg.MQTT.Username != "env-user" {
		t.Errorf("Expected username from env 'env-user', got '%s'", cfg.MQTT.Username)
	}
	if cfg.MQTT.Password != "env-pass" {
		t.Errorf("Expected password from env 'env-pass', got '%s'", cfg.MQTT.Password)
	}
}

func TestValidate_MissingBroker(t *testing.T) {
	cfg := &Config{}
	cfg.Capture.OutputFile = "/tmp/test.jsonl"
	cfg.MQTT.Topics = []string{"test"}
	cfg.MQTT.Port = 1883

	err := cfg.Validate()
	if err == nil {
		t.Error("Expected validation error for missing broker")
	}
	if err.Error() != "mqtt.broker is required" {
		t.Errorf("Expected 'mqtt.broker is required', got '%s'", err.Error())
	}
}

func TestValidate_MissingOutputFile(t *testing.T) {
	cfg := &Config{}
	cfg.MQTT.Broker = "test.broker"
	cfg.MQTT.Topics = []string{"test"}
	cfg.MQTT.Port = 1883

	err := cfg.Validate()
	if err == nil {
		t.Error("Expected validation error for missing output_file")
	}
	if err.Error() != "capture.output_file is required" {
		t.Errorf("Expected 'capture.output_file is required', got '%s'", err.Error())
	}
}

func TestValidate_InvalidPort(t *testing.T) {
	tests := []struct {
		port        int
		shouldError bool
	}{
		{0, true},
		{-1, true},
		{65536, true},
		{1, false},
		{1883, false},
		{65535, false},
	}

	for _, tt := range tests {
		cfg := &Config{}
		cfg.MQTT.Broker = "test.broker"
		cfg.Capture.OutputFile = "/tmp/test.jsonl"
		cfg.MQTT.Topics = []string{"test"}
		cfg.MQTT.Port = tt.port

		err := cfg.Validate()
		if tt.shouldError && err == nil {
			t.Errorf("Expected validation error for port %d", tt.port)
		}
		if !tt.shouldError && err != nil {
			t.Errorf("Unexpected validation error for port %d: %v", tt.port, err)
		}
	}
}

func TestValidate_EmptyTopics(t *testing.T) {
	cfg := &Config{}
	cfg.MQTT.Broker = "test.broker"
	cfg.Capture.OutputFile = "/tmp/test.jsonl"
	cfg.MQTT.Port = 1883
	cfg.MQTT.Topics = []string{}

	err := cfg.Validate()
	if err == nil {
		t.Error("Expected validation error for empty topics")
	}
}

func TestGetBrokerURL(t *testing.T) {
	tests := []struct {
		name       string
		broker     string
		port       int
		useTLS     bool
		expectedURL string
	}{
		{"TCP without TLS", "broker.example.com", 1883, false, "tcp://broker.example.com:1883"},
		{"SSL with TLS", "broker.example.com", 8883, true, "ssl://broker.example.com:8883"},
		{"Custom port", "192.168.1.100", 9999, false, "tcp://192.168.1.100:9999"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &Config{}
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

func TestMaskPassword(t *testing.T) {
	tests := []struct {
		name     string
		password string
		expected string
	}{
		{"Empty password", "", "<empty>"},
		{"Short password", "abc", "****"},
		{"Medium password", "abcd", "****"},
		{"Long password", "password123", "pa****23"},
		{"Very long password", "SuperSecretPassword", "Su****rd"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &Config{}
			cfg.MQTT.Password = tt.password

			masked := cfg.MaskPassword()
			if masked != tt.expected {
				t.Errorf("Expected masked password '%s', got '%s'", tt.expected, masked)
			}
		})
	}
}

func TestLoadConfig_FileNotFound(t *testing.T) {
	tmpDir := t.TempDir()
	nonExistentFile := filepath.Join(tmpDir, "nonexistent.yaml")

	// Since the file doesn't exist and has .yaml extension, it should try to use it
	// but fail validation because required fields are missing
	_, err := LoadConfig(nonExistentFile)
	if err == nil {
		t.Error("Expected error for non-existent config file")
	}
}
