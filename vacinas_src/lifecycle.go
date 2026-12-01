package main

import (
	"fmt"
	"net/http"
	"sync"
	"time"
)

// A tab holds a live SSE connection. A short grace period allows navigation,
// refresh and automatic EventSource reconnection without stopping the app.
type tabLifecycle struct {
	mu         sync.Mutex
	active     int
	grace      time.Duration
	timer      *time.Timer
	generation uint64
	stopped    bool
	done       chan struct{}
}

func newTabLifecycle(startup, grace time.Duration) *tabLifecycle {
	t := &tabLifecycle{grace: grace, done: make(chan struct{})}
	t.mu.Lock()
	t.armLocked(startup)
	t.mu.Unlock()
	return t
}

func (t *tabLifecycle) cancelLocked() {
	t.generation++
	if t.timer != nil {
		t.timer.Stop()
		t.timer = nil
	}
}

func (t *tabLifecycle) armLocked(delay time.Duration) {
	t.cancelLocked()
	generation := t.generation
	t.timer = time.AfterFunc(delay, func() {
		t.mu.Lock()
		defer t.mu.Unlock()
		if !t.stopped && t.active == 0 && generation == t.generation {
			t.stopLocked()
		}
	})
}

func (t *tabLifecycle) attach() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.stopped {
		return false
	}
	t.cancelLocked()
	t.active++
	return true
}

func (t *tabLifecycle) detach() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.active--
	if !t.stopped && t.active == 0 {
		t.armLocked(t.grace)
	}
}

func (t *tabLifecycle) stopLocked() {
	if t.stopped {
		return
	}
	t.stopped = true
	t.cancelLocked()
	close(t.done)
}

func (t *tabLifecycle) stop() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.stopLocked()
}

func (t *tabLifecycle) serve(w http.ResponseWriter, r *http.Request) {
	if !t.attach() {
		http.Error(w, "Aplicativo encerrando", http.StatusServiceUnavailable)
		return
	}
	defer t.detach()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	controller := http.NewResponseController(w)
	// Refresh the per-write deadline for this stream only; retain normal
	// server timeouts for forms and database backup requests.
	send := func() error {
		if err := controller.SetWriteDeadline(time.Now().Add(10 * time.Second)); err != nil {
			return err
		}
		if _, err := fmt.Fprint(w, "retry: 1000\n: conectado\n\n"); err != nil {
			return err
		}
		return controller.Flush()
	}
	if send() != nil {
		return
	}
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-t.done:
			return
		case <-ticker.C:
			if send() != nil {
				return
			}
		}
	}
}
