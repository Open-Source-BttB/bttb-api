package ingest

import (
	"context"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"bttb/utils"
)

type Metrics struct {
	Enqueued    uint64
	Dropped     uint64
	Flushed     uint64
	LastBatch   uint64
	LastFlushAt time.Time
}

type Writer struct {
	events         chan Event
	flushInterval  time.Duration
	flushThreshold int
	stopCh         chan struct{}
	doneCh         chan struct{}

	enqueued  atomic.Uint64
	dropped   atomic.Uint64
	flushed   atomic.Uint64
	lastBatch atomic.Uint64

	lastFlushMu sync.RWMutex
	lastFlushAt time.Time
}

var (
	defaultWriter *Writer
	defaultMu     sync.RWMutex
)

func StartDefault() {
	defaultMu.Lock()
	defer defaultMu.Unlock()
	if defaultWriter != nil {
		return
	}
	defaultWriter = NewWriter()
	go defaultWriter.run()
}

func StopDefault(ctx context.Context) error {
	defaultMu.Lock()
	w := defaultWriter
	defaultWriter = nil
	defaultMu.Unlock()
	if w == nil {
		return nil
	}
	return w.Stop(ctx)
}

func Enqueue(event Event) bool {
	defaultMu.RLock()
	w := defaultWriter
	defaultMu.RUnlock()
	if w == nil {
		return false
	}
	return w.Enqueue(event)
}

func ShouldThrottle() bool {
	defaultMu.RLock()
	w := defaultWriter
	defaultMu.RUnlock()
	if w == nil {
		return false
	}
	return w.ShouldThrottle()
}

func Snapshot() Metrics {
	defaultMu.RLock()
	w := defaultWriter
	defaultMu.RUnlock()
	if w == nil {
		return Metrics{}
	}
	return w.Snapshot()
}

func NewWriter() *Writer {
	bufferSize := utils.GetEnvAsInt("EMAIL_EVENT_BUFFER_SIZE", 50000)
	if bufferSize < 1 {
		bufferSize = 50000
	}
	flushIntervalMs := utils.GetEnvAsInt("EMAIL_EVENT_FLUSH_INTERVAL_MS", 500)
	if flushIntervalMs < 1 {
		flushIntervalMs = 500
	}
	flushThreshold := utils.GetEnvAsInt("EMAIL_EVENT_FLUSH_THRESHOLD", 1000)
	if flushThreshold < 1 {
		flushThreshold = 1000
	}
	return &Writer{
		events:         make(chan Event, bufferSize),
		flushInterval:  time.Duration(flushIntervalMs) * time.Millisecond,
		flushThreshold: flushThreshold,
		stopCh:         make(chan struct{}),
		doneCh:         make(chan struct{}),
	}
}

func (w *Writer) Enqueue(event Event) bool {
	select {
	case w.events <- event:
		w.enqueued.Add(1)
		return true
	default:
		w.dropped.Add(1)
		return false
	}
}

func (w *Writer) ShouldThrottle() bool {
	capacity := cap(w.events)
	if capacity == 0 {
		return false
	}
	return len(w.events) >= int(float64(capacity)*0.95)
}

func (w *Writer) Stop(ctx context.Context) error {
	close(w.stopCh)
	select {
	case <-w.doneCh:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (w *Writer) Snapshot() Metrics {
	w.lastFlushMu.RLock()
	lastFlushAt := w.lastFlushAt
	w.lastFlushMu.RUnlock()
	return Metrics{
		Enqueued:    w.enqueued.Load(),
		Dropped:     w.dropped.Load(),
		Flushed:     w.flushed.Load(),
		LastBatch:   w.lastBatch.Load(),
		LastFlushAt: lastFlushAt,
	}
}

func (w *Writer) run() {
	defer close(w.doneCh)

	ticker := time.NewTicker(w.flushInterval)
	defer ticker.Stop()

	buffer := make([]Event, 0, w.flushThreshold)
	flush := func() {
		if len(buffer) == 0 {
			return
		}
		if err := flushBatch(context.Background(), buffer); err != nil {
			log.Printf("email ingest flush failed: %v", err)
			return
		}
		w.flushed.Add(uint64(len(buffer)))
		w.lastBatch.Store(uint64(len(buffer)))
		w.lastFlushMu.Lock()
		w.lastFlushAt = time.Now().UTC()
		w.lastFlushMu.Unlock()
		buffer = buffer[:0]
	}

	for {
		select {
		case event := <-w.events:
			buffer = append(buffer, event)
			queued := len(w.events)
			capacity := cap(w.events)
			if len(buffer) >= w.flushThreshold || (capacity > 0 && queued >= int(float64(capacity)*0.80)) {
				flush()
			}
		case <-ticker.C:
			flush()
		case <-w.stopCh:
			for {
				select {
				case event := <-w.events:
					buffer = append(buffer, event)
				default:
					flush()
					return
				}
			}
		}
	}
}
