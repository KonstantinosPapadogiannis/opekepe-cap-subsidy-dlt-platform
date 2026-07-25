// Package sse is a tiny in-memory pub/sub broadcaster for Server-Sent Events.
// One Hub lives per backend process. It exists purely to fan chaincode events
// the backend already subscribes to (see svc.Service.Listen) out to any
// connected browser tabs, so open dashboards can refresh live instead of
// waiting on a poll interval or a manual reload.
package sse

import "sync"

// Msg is one broadcastable event: the chaincode event name and its raw payload.
type Msg struct {
	Event string
	Data  []byte
}

// Hub fans out Msg values to any number of registered client channels. The
// zero value is not usable; construct with NewHub.
type Hub struct {
	mu      sync.Mutex
	clients map[chan Msg]struct{}
}

// NewHub returns a ready-to-use Hub.
func NewHub() *Hub {
	return &Hub{clients: make(map[chan Msg]struct{})}
}

// clientBuffer is the per-client channel capacity. A client that falls this
// far behind is slow/stuck and gets its messages dropped rather than ever
// blocking Broadcast — see Broadcast's non-blocking send.
const clientBuffer = 16

// Register adds a new client and returns its channel. The caller must call
// Unregister (typically via defer) when done, on every exit path, to avoid
// leaking the entry.
func (h *Hub) Register() chan Msg {
	ch := make(chan Msg, clientBuffer)
	h.mu.Lock()
	h.clients[ch] = struct{}{}
	h.mu.Unlock()
	return ch
}

// Unregister removes a client and closes its channel. Safe to call with a
// channel that was never registered or already unregistered.
func (h *Hub) Unregister(ch chan Msg) {
	h.mu.Lock()
	if _, ok := h.clients[ch]; ok {
		delete(h.clients, ch)
		close(ch)
	}
	h.mu.Unlock()
}

// Broadcast fans msg out to every registered client. It NEVER blocks: a
// client whose buffer is full is skipped (counted in dropped) rather than
// stalling the caller — Broadcast is called from the same goroutine that
// processes real chaincode events (svc.Service.listenLoop), so a slow or
// stuck browser tab must never be able to delay orchestration.
//
// The send loop runs under the same lock Unregister uses to close a client's
// channel, so a channel can never be closed while Broadcast is sending to it
// (which would otherwise be a data race, and can panic). Holding the lock for
// the loop is safe because every send is itself non-blocking (select/default).
func (h *Hub) Broadcast(event string, data []byte) (sent, dropped int) {
	msg := Msg{Event: event, Data: data}

	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.clients {
		select {
		case ch <- msg:
			sent++
		default:
			dropped++
		}
	}
	return sent, dropped
}
