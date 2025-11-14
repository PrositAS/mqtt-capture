package capture

import (
	"crypto/tls"
	"fmt"
	"log"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
	"mqtt-capture/config"
)

// MQTTClient wraps the MQTT client and provides connection management
type MQTTClient struct {
	client   mqtt.Client
	config   *config.Config
	recorder *Recorder
	logger   *log.Logger
}

// NewMQTTClient creates a new MQTT client with the given configuration
func NewMQTTClient(cfg *config.Config, recorder *Recorder, logger *log.Logger) (*MQTTClient, error) {
	mc := &MQTTClient{
		config:   cfg,
		recorder: recorder,
		logger:   logger,
	}

	opts := mqtt.NewClientOptions()
	opts.AddBroker(cfg.GetBrokerURL())
	opts.SetClientID(cfg.MQTT.ClientID)

	if cfg.MQTT.Username != "" {
		opts.SetUsername(cfg.MQTT.Username)
		opts.SetPassword(cfg.MQTT.Password)
	}

	// Connection settings
	opts.SetKeepAlive(time.Duration(cfg.MQTT.KeepAlive) * time.Second)
	opts.SetCleanSession(cfg.MQTT.CleanStart)
	opts.SetAutoReconnect(true)
	opts.SetMaxReconnectInterval(30 * time.Second)
	opts.SetConnectRetryInterval(2 * time.Second)
	opts.SetOrderMatters(false) // Allow parallel processing

	// TLS configuration
	if cfg.MQTT.UseTLS {
		tlsConfig := &tls.Config{
			InsecureSkipVerify: cfg.MQTT.SkipVerify,
		}
		opts.SetTLSConfig(tlsConfig)
	}

	// Connection callbacks
	opts.SetOnConnectHandler(mc.onConnect)
	opts.SetConnectionLostHandler(mc.onConnectionLost)

	// Default message handler (non-blocking)
	opts.SetDefaultPublishHandler(mc.messageHandler)

	mc.client = mqtt.NewClient(opts)
	return mc, nil
}

// Connect establishes connection to the MQTT broker
func (mc *MQTTClient) Connect() error {
	mc.logger.Printf("Connecting to MQTT broker: %s", mc.config.GetBrokerURL())

	token := mc.client.Connect()
	if !token.WaitTimeout(10 * time.Second) {
		return fmt.Errorf("connection timeout")
	}

	if err := token.Error(); err != nil {
		return fmt.Errorf("connection failed: %w", err)
	}

	mc.logger.Printf("Connected to MQTT broker")
	return nil
}

// Disconnect cleanly disconnects from the MQTT broker
func (mc *MQTTClient) Disconnect() {
	mc.logger.Printf("Disconnecting from MQTT broker...")

	// Unsubscribe from all topics
	for _, topic := range mc.config.MQTT.Topics {
		mc.logger.Printf("Unsubscribing from topic: %s", topic)
		if token := mc.client.Unsubscribe(topic); token.Wait() && token.Error() != nil {
			mc.logger.Printf("Warning: failed to unsubscribe from %s: %v", topic, token.Error())
		}
	}

	mc.client.Disconnect(250) // 250ms grace period
	mc.logger.Printf("Disconnected from MQTT broker")
}

// onConnect is called when the connection is established
func (mc *MQTTClient) onConnect(client mqtt.Client) {
	mc.logger.Printf("Connected to broker, subscribing to topics...")

	for _, topic := range mc.config.MQTT.Topics {
		mc.logger.Printf("Subscribing to topic: %s", topic)
		token := client.Subscribe(topic, 0, nil) // QoS 0 for subscription
		if token.Wait() && token.Error() != nil {
			mc.logger.Printf("ERROR: Failed to subscribe to %s: %v", topic, token.Error())
		} else {
			mc.logger.Printf("Successfully subscribed to: %s", topic)
		}
	}
}

// onConnectionLost is called when the connection is lost
func (mc *MQTTClient) onConnectionLost(client mqtt.Client, err error) {
	mc.logger.Printf("WARNING: Connection lost: %v", err)
	mc.logger.Printf("Auto-reconnect is enabled, will attempt to reconnect...")
}

// messageHandler processes incoming MQTT messages (non-blocking)
func (mc *MQTTClient) messageHandler(client mqtt.Client, msg mqtt.Message) {
	// Send to recorder in non-blocking fashion
	select {
	case mc.recorder.msgChan <- msg:
		// Message queued successfully
	default:
		// Channel is full, log warning
		mc.logger.Printf("WARNING: Message buffer full, dropping message from topic: %s", msg.Topic())
	}
}
