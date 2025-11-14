package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"mqtt-capture/capture"
	"mqtt-capture/config"
)

var (
	version = "1.0.0"
)

func main() {
	// Parse command-line flags
	configPath := flag.String("config", ".", "Path to configuration directory")
	showVersion := flag.Bool("version", false, "Show version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Printf("mqtt-capture version %s\n", version)
		os.Exit(0)
	}

	// Set up logger
	logger := log.New(os.Stdout, "", log.LstdFlags)
	logger.Printf("Starting mqtt-capture version %s", version)

	// Load configuration
	cfg, err := config.LoadConfig(*configPath)
	if err != nil {
		logger.Fatalf("Failed to load configuration: %v", err)
	}

	logger.Printf("Configuration loaded successfully")
	logger.Printf("MQTT Broker: %s", cfg.GetBrokerURL())
	logger.Printf("MQTT Client ID: %s", cfg.MQTT.ClientID)
	logger.Printf("MQTT Username: %s", cfg.MQTT.Username)
	logger.Printf("MQTT Password: %s", cfg.MaskPassword())
	logger.Printf("MQTT Topics: %v", cfg.MQTT.Topics)
	logger.Printf("Output File: %s", cfg.Capture.OutputFile)
	logger.Printf("Buffer Size: %d", cfg.Capture.BufferSize)
	logger.Printf("Flush Interval: %ds", cfg.Capture.FlushIntervalS)
	if cfg.Duration.CaptureSeconds > 0 {
		logger.Printf("Capture Duration: %ds", cfg.Duration.CaptureSeconds)
	} else {
		logger.Printf("Capture Duration: unlimited (until SIGINT/SIGTERM)")
	}

	// Create writer
	writer, err := capture.NewWriter(cfg, logger)
	if err != nil {
		logger.Fatalf("Failed to create writer: %v", err)
	}
	defer func() {
		if err := writer.Close(); err != nil {
			logger.Printf("ERROR: Failed to close writer: %v", err)
		}
	}()

	// Create recorder
	recorder := capture.NewRecorder(cfg, writer, logger)
	recorder.Start()

	// Create MQTT client
	mqttClient, err := capture.NewMQTTClient(cfg, recorder, logger)
	if err != nil {
		logger.Fatalf("Failed to create MQTT client: %v", err)
	}

	// Connect to MQTT broker
	if err := mqttClient.Connect(); err != nil {
		logger.Fatalf("Failed to connect to MQTT broker: %v", err)
	}
	defer mqttClient.Disconnect()

	// Set up signal handling for graceful shutdown
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)

	// Set up duration timer if configured
	var durationTimer <-chan time.Time
	if cfg.Duration.CaptureSeconds > 0 {
		timer := time.NewTimer(time.Duration(cfg.Duration.CaptureSeconds) * time.Second)
		durationTimer = timer.C
		logger.Printf("Capture timer started for %d seconds", cfg.Duration.CaptureSeconds)
	}

	// Start statistics reporter
	statsTicker := time.NewTicker(10 * time.Second)
	defer statsTicker.Stop()

	// Wait for signal or duration timer
	running := true
	for running {
		select {
		case sig := <-sigChan:
			logger.Printf("Received signal: %v", sig)
			running = false

		case <-durationTimer:
			logger.Printf("Capture duration elapsed")
			running = false

		case <-statsTicker.C:
			// Print statistics
			stats := recorder.GetStats()
			bufferUsage := recorder.GetBufferUsage()
			fileSize, _ := writer.GetFileSize()
			logger.Printf("Stats: received=%d written=%d dropped=%d buffer=%.1f%% filesize=%d bytes",
				stats.MessagesReceived,
				stats.MessagesWritten,
				stats.MessagesDropped,
				bufferUsage,
				fileSize)
		}
	}

	// Graceful shutdown
	logger.Printf("Initiating graceful shutdown...")
	shutdownCtx, shutdownCancel := context.WithTimeout(
		context.Background(),
		time.Duration(cfg.Duration.ShutdownTimeout)*time.Second,
	)
	defer shutdownCancel()

	// Stop recorder (this will flush remaining messages)
	if err := recorder.Stop(shutdownCtx); err != nil {
		logger.Printf("WARNING: Recorder shutdown error: %v", err)
	}

	logger.Printf("Shutdown complete")
}
