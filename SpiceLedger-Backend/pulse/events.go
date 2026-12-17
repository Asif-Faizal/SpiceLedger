package pulse

import (
	"context"
	"sync"
	"time"

	"github.com/Asif-Faizal/SpiceLedger-Backend/util"
)

// Event types published to Pulse Desk.
const (
	EvSyncStarted        = "sync.started"
	EvSyncCompleted      = "sync.completed"
	EvSyncFailed         = "sync.failed"
	EvSourceChecked      = "source.checked"
	EvSourceAvailability = "source.availability.changed"
	EvAuctionAvailable   = "auction.data.available"
	EvRecordsUpserted    = "records.upserted"
	EvRecordsCorrected   = "records.corrected"
	EvValidation         = "validation.mismatch"
	EvParseError         = "source.parse.error"
	EvCollectError       = "source.collect.error"
	EvGradeMapping       = "grade.mapping.changed"
	EvGradeUnmapped      = "grade.unmapped"
	EvPublishStarted     = "prices.publishing"
	EvPublishSucceeded   = "prices.published"
	EvPublishFailed      = "prices.publish.failed"
)

// EventStore persists events (durable IDs and Last-Event-ID replay).
type EventStore interface {
	InsertEvent(ctx context.Context, e *Event) error
	EventsAfter(ctx context.Context, after int64, limit int) ([]Event, error)
	LatestEventID(ctx context.Context) (int64, error)
}

// Hub fans events out to connected SSE clients. Each subscriber has a bounded buffer; a client that
// falls behind is disconnected and recovers by reconnecting with Last-Event-ID (replayed from the DB).
type Hub struct {
	store  EventStore
	logger util.Logger
	buffer int

	mu   sync.Mutex
	subs map[chan Event]struct{}
}

// NewHub returns a hub with the given per-client buffer.
func NewHub(store EventStore, logger util.Logger, buffer int) *Hub {
	if buffer <= 0 {
		buffer = 64
	}
	return &Hub{store: store, logger: logger, buffer: buffer, subs: map[chan Event]struct{}{}}
}

// Publish persists and broadcasts an event. Publishing never blocks on slow clients, and Pulse keeps
// working with no clients connected.
func (h *Hub) Publish(ctx context.Context, typ, level string, payload map[string]any) Event {
	if level == "" {
		level = "info"
	}
	e := Event{Type: typ, Level: level, Payload: payload, CreatedAt: time.Now()}
	if err := h.store.InsertEvent(context.WithoutCancel(ctx), &e); err != nil {
		h.logger.Service().Error().Err(err).Str("event", typ).Msg("persist event failed")
	}
	log := h.logger.Service().Info()
	if level == "warn" {
		log = h.logger.Service().Warn()
	} else if level == "error" {
		log = h.logger.Service().Error()
	}
	log.Str("event", typ).Int64("event_id", e.ID).Interface("payload", payload).Msg("pulse event")

	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs {
		select {
		case ch <- e:
		default:
			delete(h.subs, ch) // slow consumer: drop; client reconnects and replays
			close(ch)
		}
	}
	return e
}

// Subscribe registers a client channel.
func (h *Hub) Subscribe() chan Event {
	ch := make(chan Event, h.buffer)
	h.mu.Lock()
	h.subs[ch] = struct{}{}
	h.mu.Unlock()
	return ch
}

// Unsubscribe removes a client channel (safe if already dropped).
func (h *Hub) Unsubscribe(ch chan Event) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := h.subs[ch]; ok {
		delete(h.subs, ch)
		close(ch)
	}
}

// Clients returns the number of connected clients.
func (h *Hub) Clients() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.subs)
}
