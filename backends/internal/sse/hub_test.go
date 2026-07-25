package sse

import (
	"sync"
	"testing"
	"time"
)

func TestHubRegisterReturnsUsableChannel(t *testing.T) {
	h := NewHub()
	ch := h.Register()
	defer h.Unregister(ch)

	h.Broadcast("evt", []byte("payload"))

	select {
	case msg := <-ch:
		if msg.Event != "evt" || string(msg.Data) != "payload" {
			t.Errorf("got %+v, want {evt payload}", msg)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for broadcast message")
	}
}

func TestHubBroadcastFansOutToMultipleClients(t *testing.T) {
	h := NewHub()
	var chans []chan Msg
	for i := 0; i < 3; i++ {
		ch := h.Register()
		defer h.Unregister(ch)
		chans = append(chans, ch)
	}

	sent, dropped := h.Broadcast("evt", []byte("x"))
	if sent != 3 || dropped != 0 {
		t.Errorf("Broadcast = (sent=%d, dropped=%d), want (3, 0)", sent, dropped)
	}
	for i, ch := range chans {
		select {
		case msg := <-ch:
			if msg.Event != "evt" {
				t.Errorf("client %d: got event %q, want %q", i, msg.Event, "evt")
			}
		case <-time.After(time.Second):
			t.Fatalf("client %d: timed out waiting for message", i)
		}
	}
}

func TestHubUnregisterStopsDelivery(t *testing.T) {
	h := NewHub()
	ch := h.Register()
	h.Unregister(ch)

	sent, _ := h.Broadcast("evt", []byte("x"))
	if sent != 0 {
		t.Errorf("Broadcast after Unregister: sent = %d, want 0", sent)
	}
}

func TestHubBroadcastNonBlockingWhenBufferFull(t *testing.T) {
	h := NewHub()
	ch := h.Register()
	defer h.Unregister(ch)

	// Fill the buffer without ever reading it.
	for i := 0; i < clientBuffer; i++ {
		h.Broadcast("evt", []byte("x"))
	}

	done := make(chan struct{})
	var sent, dropped int
	go func() {
		sent, dropped = h.Broadcast("evt", []byte("overflow"))
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Broadcast blocked on a full client buffer")
	}
	if sent != 0 || dropped != 1 {
		t.Errorf("overflow Broadcast = (sent=%d, dropped=%d), want (0, 1)", sent, dropped)
	}
}

func TestHubBroadcastConcurrentSafe(t *testing.T) {
	h := NewHub()
	var wg sync.WaitGroup

	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ch := h.Register()
			h.Broadcast("evt", []byte("x"))
			<-time.After(time.Millisecond)
			h.Unregister(ch)
		}()
	}
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			h.Broadcast("concurrent", []byte("y"))
		}()
	}
	wg.Wait()
}

func TestHubUnregisterUnknownChannelIsSafe(t *testing.T) {
	h := NewHub()
	unknown := make(chan Msg, 1)
	h.Unregister(unknown) // never registered

	ch := h.Register()
	h.Unregister(ch)
	h.Unregister(ch) // already unregistered
}
