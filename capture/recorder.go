package capture

import (
	"context"
	"log"
	"sync"

	mqtt "github.com/eclipse/paho.mqtt.golang"
	"mqtt-capture/config"
	"mqtt-capture/models"
)

// Recorder manages message capture and buffering
type Recorder struct {
	config      *config.Config
	msgChan     chan mqtt.Message
	writer      *Writer
	logger      *log.Logger
	wg          sync.WaitGroup
	stopOnce    sync.Once
	ctx         context.Context
	cancel      context.CancelFunc
	stats       RecorderStats
	statsMutex  sync.RWMutex
}

// RecorderStats tracks capture statistics
type RecorderStats struct {
	MessagesReceived uint64
	MessagesWritten  uint64
	MessagesDropped  uint64
	BytesWritten     uint64
}

// NewRecorder creates a new message recorder
func NewRecorder(cfg *config.Config, writer *Writer, logger *log.Logger) *Recorder {
	ctx, cancel := context.WithCancel(context.Background())

	return &Recorder{
		config:  cfg,
		msgChan: make(chan mqtt.Message, cfg.Capture.BufferSize),
		writer:  writer,
		logger:  logger,
		ctx:     ctx,
		cancel:  cancel,
	}
}

// Start begins processing messages from the channel
func (r *Recorder) Start() {
	r.wg.Add(1)
	go r.processMessages()
	r.logger.Printf("Message recorder started with buffer size: %d", r.config.Capture.BufferSize)
}

// Stop gracefully stops the recorder and flushes remaining messages
func (r *Recorder) Stop(timeout context.Context) error {
	r.logger.Printf("Stopping message recorder...")

	// Signal goroutines to stop
	r.stopOnce.Do(func() {
		r.cancel()
	})

	// Close the message channel to stop accepting new messages
	close(r.msgChan)

	// Wait for processing to complete with timeout
	done := make(chan struct{})
	go func() {
		r.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		r.logger.Printf("Message recorder stopped cleanly")
	case <-timeout.Done():
		r.logger.Printf("WARNING: Message recorder shutdown timed out")
		return timeout.Err()
	}

	// Print final statistics
	stats := r.GetStats()
	r.logger.Printf("Final statistics:")
	r.logger.Printf("  Messages received: %d", stats.MessagesReceived)
	r.logger.Printf("  Messages written: %d", stats.MessagesWritten)
	r.logger.Printf("  Messages dropped: %d", stats.MessagesDropped)
	r.logger.Printf("  Bytes written: %d", stats.BytesWritten)

	return nil
}

// processMessages continuously processes messages from the channel
func (r *Recorder) processMessages() {
	defer r.wg.Done()

	for {
		select {
		case msg, ok := <-r.msgChan:
			if !ok {
				// Channel closed, drain any remaining messages
				r.logger.Printf("Message channel closed, processing complete")
				return
			}

			r.incrementStat("received")

			// Convert to captured message
			capturedMsg := models.NewCapturedMessage(msg, r.config.MQTT.ClientID)

			// Write to file
			bytesWritten, err := r.writer.Write(capturedMsg)
			if err != nil {
				r.logger.Printf("ERROR: Failed to write message: %v", err)
				r.incrementStat("dropped")
			} else {
				r.incrementStat("written")
				r.addBytes(uint64(bytesWritten))
			}

		case <-r.ctx.Done():
			// Context cancelled, but continue processing remaining messages
			r.logger.Printf("Context cancelled, draining message buffer...")
		}
	}
}

// GetStats returns current capture statistics
func (r *Recorder) GetStats() RecorderStats {
	r.statsMutex.RLock()
	defer r.statsMutex.RUnlock()
	return r.stats
}

// incrementStat increments a statistic counter
func (r *Recorder) incrementStat(stat string) {
	r.statsMutex.Lock()
	defer r.statsMutex.Unlock()

	switch stat {
	case "received":
		r.stats.MessagesReceived++
	case "written":
		r.stats.MessagesWritten++
	case "dropped":
		r.stats.MessagesDropped++
	}
}

// addBytes adds to the bytes written counter
func (r *Recorder) addBytes(bytes uint64) {
	r.statsMutex.Lock()
	defer r.statsMutex.Unlock()
	r.stats.BytesWritten += bytes
}

// GetBufferUsage returns the current buffer usage (0-100%)
func (r *Recorder) GetBufferUsage() float64 {
	bufferSize := cap(r.msgChan)
	if bufferSize == 0 {
		return 0
	}
	return float64(len(r.msgChan)) / float64(bufferSize) * 100
}
