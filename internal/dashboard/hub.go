package dashboard

import (
	"encoding/json"
	"sync"
)

// Event is a named SSE event with a JSON-serialisable payload.
type Event struct {
	Type string
	Data any
}

// Hub manages SSE client subscriptions and broadcasts events.
type Hub struct {
	mu      sync.RWMutex
	clients map[chan Event]struct{}
}

// NewHub creates a ready-to-use Hub.
func NewHub() *Hub {
	return &Hub{clients: make(map[chan Event]struct{})}
}

// Subscribe registers a new client and returns its event channel.
func (h *Hub) Subscribe() chan Event {
	ch := make(chan Event, 16)
	h.mu.Lock()
	h.clients[ch] = struct{}{}
	h.mu.Unlock()
	return ch
}

// Unsubscribe removes a client channel and closes it.
func (h *Hub) Unsubscribe(ch chan Event) {
	h.mu.Lock()
	delete(h.clients, ch)
	h.mu.Unlock()
	close(ch)
}

// Broadcast sends an event to all connected clients.
// Slow clients are dropped (non-blocking send).
func (h *Hub) Broadcast(eventType string, data any) {
	e := Event{Type: eventType, Data: data}
	h.mu.RLock()
	defer h.mu.RUnlock()
	for ch := range h.clients {
		select {
		case ch <- e:
		default:
			// drop slow client
		}
	}
}

// marshalEvent serialises an Event into the SSE wire format.
func marshalEvent(e Event) ([]byte, error) {
	payload, err := json.Marshal(e.Data)
	if err != nil {
		return nil, err
	}
	out := "event: " + e.Type + "\ndata: " + string(payload) + "\n\n"
	return []byte(out), nil
}
