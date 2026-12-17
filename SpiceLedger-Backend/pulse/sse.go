package pulse

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	sseRetryMillis = 5000
	sseReplayLimit = 500
)

// writeEvent writes one SSE frame.
func writeEvent(w http.ResponseWriter, e Event) error {
	data, err := json.Marshal(map[string]any{"id": e.ID, "type": e.Type, "level": e.Level, "payload": e.Payload,
		"created_at": e.CreatedAt})
	if err != nil {
		return err
	}
	var b strings.Builder
	if e.ID > 0 {
		fmt.Fprintf(&b, "id: %d\n", e.ID)
	}
	fmt.Fprintf(&b, "event: %s\ndata: %s\n\n", e.Type, data)
	_, err = w.Write([]byte(b.String()))
	return err
}

// events streams Pulse events (text/event-stream). Clients resume with Last-Event-ID; missed events are
// replayed from the durable event log, so no per-client state survives a disconnect.
func (a *API) events(w http.ResponseWriter, r *http.Request) {
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Time{}) // streaming: no server write timeout
	ctx := r.Context()

	var lastID int64
	if v := r.Header.Get("Last-Event-ID"); v != "" {
		lastID, _ = strconv.ParseInt(v, 10, 64)
	} else if v := r.URL.Query().Get("last_event_id"); v != "" {
		lastID, _ = strconv.ParseInt(v, 10, 64)
	}

	// Subscribe before replay so nothing published in between is lost; duplicates are skipped by id.
	ch := a.Hub.Subscribe()
	defer a.Hub.Unsubscribe(ch)

	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache, no-transform")
	h.Set("Connection", "keep-alive")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	if _, err := fmt.Fprintf(w, "retry: %d\n\n", sseRetryMillis); err != nil {
		return
	}

	if lastID > 0 {
		for {
			batch, err := a.Store.EventsAfter(ctx, lastID, sseReplayLimit)
			if err != nil {
				a.Logger.Service().Error().Err(err).Msg("sse replay")
				return
			}
			for _, e := range batch {
				if writeEvent(w, e) != nil {
					return
				}
				lastID = e.ID
			}
			if len(batch) < sseReplayLimit {
				break
			}
		}
	} else if latest, err := a.Store.LatestEventID(ctx); err == nil {
		lastID = latest
	}
	_ = writeEvent(w, Event{Type: "stream.ready", Level: "info", CreatedAt: time.Now(),
		Payload: map[string]any{"last_event_id": lastID, "heartbeat_seconds": int(a.Cfg.SSEHeartbeat.Seconds())}})
	if rc.Flush() != nil {
		return
	}

	hb := a.Cfg.SSEHeartbeat
	if hb <= 0 {
		hb = 15 * time.Second
	}
	ticker := time.NewTicker(hb)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case e, open := <-ch:
			if !open {
				return // dropped as a slow consumer; the client reconnects with Last-Event-ID
			}
			if e.ID > 0 && e.ID <= lastID {
				continue
			}
			if writeEvent(w, e) != nil || rc.Flush() != nil {
				return
			}
			if e.ID > 0 {
				lastID = e.ID
			}
		case <-ticker.C:
			if _, err := fmt.Fprintf(w, ": heartbeat %d\n\n", time.Now().Unix()); err != nil || rc.Flush() != nil {
				return
			}
		}
	}
}
