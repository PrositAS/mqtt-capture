package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/viper"
)

type Config struct {
	MQTT struct {
		Broker     string   `mapstructure:"broker"`
		Port       int      `mapstructure:"port"`
		ClientID   string   `mapstructure:"client_id"`
		Username   string   `mapstructure:"username"`
		Password   string   `mapstructure:"password"`
		UseTLS     bool     `mapstructure:"use_tls"`
		CertFile   string   `mapstructure:"cert_file"`
		SkipVerify bool     `mapstructure:"skip_verify"`
		KeepAlive  int      `mapstructure:"keep_alive"`
		CleanStart bool     `mapstructure:"clean_start"`
		Topics     []string `mapstructure:"topics"`
	} `mapstructure:"mqtt"`

	Capture struct {
		OutputFile      string `mapstructure:"output_file"`
		BufferSize      int    `mapstructure:"buffer_size"`
		MaxMessageMB    int    `mapstructure:"max_message_mb"`
		FlushIntervalS  int    `mapstructure:"flush_interval_s"`
		RotateFileSizeMB int   `mapstructure:"rotate_size_mb"`
		MaxRotatedFiles int    `mapstructure:"max_files"`
	} `mapstructure:"capture"`

	Duration struct {
		CaptureSeconds  int `mapstructure:"seconds"`
		ShutdownTimeout int `mapstructure:"shutdown_timeout_s"`
	} `mapstructure:"duration"`

	Logging struct {
		Level  string `mapstructure:"level"`
		Format string `mapstructure:"format"`
	} `mapstructure:"logging"`
}

// LoadConfig loads configuration from file and environment variables
func LoadConfig(configPath string) (*Config, error) {
	// Check if configPath is a file or directory
	if configPath != "" {
		fileInfo, err := os.Stat(configPath)
		if err == nil {
			if fileInfo.IsDir() {
				// It's a directory, use it as config path
				viper.SetConfigName("config")
				viper.SetConfigType("yaml")
				viper.AddConfigPath(configPath)
			} else {
				// It's a file, set the file directly
				viper.SetConfigFile(configPath)
			}
		} else {
			// Path doesn't exist, try as filename in current directory
			ext := filepath.Ext(configPath)
			if ext != "" {
				// Has extension, treat as filename
				viper.SetConfigFile(configPath)
			} else {
				// No extension, treat as directory or config name
				viper.SetConfigName(configPath)
				viper.SetConfigType("yaml")
				viper.AddConfigPath(".")
			}
		}
	} else {
		viper.SetConfigName("config")
		viper.SetConfigType("yaml")
		viper.AddConfigPath(".")
		viper.AddConfigPath("./config")
	}

	// Set sensible defaults
	viper.SetDefault("mqtt.port", 1883)
	viper.SetDefault("mqtt.keep_alive", 30)
	viper.SetDefault("mqtt.clean_start", false)
	viper.SetDefault("mqtt.use_tls", false)
	viper.SetDefault("mqtt.skip_verify", false)
	viper.SetDefault("mqtt.topics", []string{"#"})

	viper.SetDefault("capture.buffer_size", 5000)
	viper.SetDefault("capture.max_message_mb", 100)
	viper.SetDefault("capture.flush_interval_s", 5)
	viper.SetDefault("capture.rotate_size_mb", 0)
	viper.SetDefault("capture.max_files", 0)

	viper.SetDefault("duration.seconds", 0)
	viper.SetDefault("duration.shutdown_timeout_s", 30)

	viper.SetDefault("logging.level", "info")
	viper.SetDefault("logging.format", "text")

	// Bind environment variables
	viper.SetEnvPrefix("MQTTCAP")
	viper.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	viper.AutomaticEnv()

	// Bind specific env vars for credentials
	viper.BindEnv("mqtt.username", "MQTT_USERNAME")
	viper.BindEnv("mqtt.password", "MQTT_PASSWORD")

	// Read config file (optional)
	if err := viper.ReadInConfig(); err != nil {
		if _, ok := err.(viper.ConfigFileNotFoundError); !ok {
			return nil, fmt.Errorf("error reading config file: %w", err)
		}
	}

	var cfg Config
	if err := viper.Unmarshal(&cfg); err != nil {
		return nil, fmt.Errorf("error unmarshaling config: %w", err)
	}

	// Validate required settings
	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	return &cfg, nil
}

// Validate checks that required configuration is present
func (c *Config) Validate() error {
	if c.MQTT.Broker == "" {
		return fmt.Errorf("mqtt.broker is required")
	}
	if c.Capture.OutputFile == "" {
		return fmt.Errorf("capture.output_file is required")
	}
	if len(c.MQTT.Topics) == 0 {
		return fmt.Errorf("at least one MQTT topic is required")
	}
	if c.MQTT.Port <= 0 || c.MQTT.Port > 65535 {
		return fmt.Errorf("mqtt.port must be between 1 and 65535")
	}
	return nil
}

// GetBrokerURL returns the complete broker URL
func (c *Config) GetBrokerURL() string {
	protocol := "tcp"
	if c.MQTT.UseTLS {
		protocol = "ssl"
	}
	return fmt.Sprintf("%s://%s:%d", protocol, c.MQTT.Broker, c.MQTT.Port)
}

// MaskPassword returns a masked version of the password for logging
func (c *Config) MaskPassword() string {
	if c.MQTT.Password == "" {
		return "<empty>"
	}
	if len(c.MQTT.Password) <= 4 {
		return "****"
	}
	return c.MQTT.Password[:2] + "****" + c.MQTT.Password[len(c.MQTT.Password)-2:]
}
