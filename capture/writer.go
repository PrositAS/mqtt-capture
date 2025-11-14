package capture

import (
	"bufio"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"sync"
	"time"

	"mqtt-capture/config"
	"mqtt-capture/models"
)

// Writer handles writing captured messages to JSONL file
type Writer struct {
	config       *config.Config
	file         *os.File
	bufferedWriter *bufio.Writer
	logger       *log.Logger
	mutex        sync.Mutex
	flushTicker  *time.Ticker
	stopFlush    chan struct{}
	wg           sync.WaitGroup
}

// NewWriter creates a new JSONL writer
func NewWriter(cfg *config.Config, logger *log.Logger) (*Writer, error) {
	// Open file for writing (create if not exists, append if exists)
	file, err := os.OpenFile(cfg.Capture.OutputFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return nil, fmt.Errorf("failed to open output file: %w", err)
	}

	w := &Writer{
		config:         cfg,
		file:           file,
		bufferedWriter: bufio.NewWriterSize(file, 64*1024), // 64KB buffer
		logger:         logger,
		stopFlush:      make(chan struct{}),
	}

	// Start periodic flushing
	if cfg.Capture.FlushIntervalS > 0 {
		w.flushTicker = time.NewTicker(time.Duration(cfg.Capture.FlushIntervalS) * time.Second)
		w.wg.Add(1)
		go w.periodicFlush()
	}

	logger.Printf("Opened output file: %s", cfg.Capture.OutputFile)
	return w, nil
}

// Write writes a captured message to the JSONL file and returns the number of bytes written
func (w *Writer) Write(msg *models.CapturedMessage) (int, error) {
	w.mutex.Lock()
	defer w.mutex.Unlock()

	// Marshal to JSON
	data, err := json.Marshal(msg)
	if err != nil {
		return 0, fmt.Errorf("failed to marshal message: %w", err)
	}

	// Write JSON line
	n1, err := w.bufferedWriter.Write(data)
	if err != nil {
		return 0, fmt.Errorf("failed to write message: %w", err)
	}

	// Write newline
	n2, err := w.bufferedWriter.WriteString("\n")
	if err != nil {
		return n1, fmt.Errorf("failed to write newline: %w", err)
	}

	return n1 + n2, nil
}

// Flush writes any buffered data to the file
func (w *Writer) Flush() error {
	w.mutex.Lock()
	defer w.mutex.Unlock()

	if err := w.bufferedWriter.Flush(); err != nil {
		return fmt.Errorf("failed to flush buffer: %w", err)
	}

	if err := w.file.Sync(); err != nil {
		return fmt.Errorf("failed to sync file: %w", err)
	}

	return nil
}

// Close closes the writer and flushes any remaining data
func (w *Writer) Close() error {
	w.logger.Printf("Closing output file...")

	// Stop periodic flushing
	if w.flushTicker != nil {
		w.flushTicker.Stop()
		close(w.stopFlush)
		w.wg.Wait()
	}

	// Final flush
	if err := w.Flush(); err != nil {
		w.logger.Printf("WARNING: Failed to flush on close: %v", err)
	}

	// Close file
	if err := w.file.Close(); err != nil {
		return fmt.Errorf("failed to close file: %w", err)
	}

	w.logger.Printf("Output file closed")
	return nil
}

// periodicFlush flushes the buffer at regular intervals
func (w *Writer) periodicFlush() {
	defer w.wg.Done()

	for {
		select {
		case <-w.flushTicker.C:
			if err := w.Flush(); err != nil {
				w.logger.Printf("ERROR: Periodic flush failed: %v", err)
			}
		case <-w.stopFlush:
			return
		}
	}
}

// GetFileSize returns the current size of the output file
func (w *Writer) GetFileSize() (int64, error) {
	w.mutex.Lock()
	defer w.mutex.Unlock()

	stat, err := w.file.Stat()
	if err != nil {
		return 0, err
	}
	return stat.Size(), nil
}
