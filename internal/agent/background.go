package agent

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
)

type background struct {
	mu      sync.Mutex
	current *task
	closed  bool
}
type task struct {
	id     string
	top    int
	count  atomic.Int64
	cancel context.CancelFunc
	done   chan struct{}
}

func (t *task) progress() obj {
	return obj{"id": t.id, "state": "running", "op": "photo.cull", "top": t.top, "unique_previews_written": t.count.Load()}
}

// Start waits for a durable intent or an immediate terminal result. Only one
// background decoder is permitted per host, bounding peak memory on laptops.
func (h *Host) Start(ctx context.Context, id string, top int) (any, error) {
	if h.Root == nil || top < 1 || top > 2000 {
		return nil, errors.New("expected configured collection and top 1..2000")
	}
	bg := &h.bg
	bg.mu.Lock()
	if bg.closed {
		bg.mu.Unlock()
		return nil, errors.New("host is closing")
	}
	if prev := bg.current; prev != nil {
		bg.mu.Unlock()
		if prev.id == id && prev.top == top {
			return prev.progress(), nil
		}
		return nil, errors.New("background decoder already busy")
	}
	child, cancel := context.WithCancel(ctx)
	t := &task{id: id, top: top, cancel: cancel, done: make(chan struct{})}
	bg.current = t
	bg.mu.Unlock()
	type answer struct {
		v   any
		err error
	}
	ready := make(chan answer, 1)
	go func() {
		defer close(t.done)
		defer cancel()
		started := false
		claim := func() { started = true; ready <- answer{t.progress(), nil} }
		st, err := h.cull(child, id, top, claim, func() { t.count.Add(1) })
		bg.mu.Lock()
		bg.current = nil
		bg.mu.Unlock()
		// If storing a result failed after claim, Status will report unknown.
		if !started {
			ready <- answer{st, err}
		}
	}()
	res := <-ready
	return res.v, res.err
}

func (h *Host) Status(id string) (any, error) {
	h.bg.mu.Lock()
	t := h.bg.current
	h.bg.mu.Unlock()
	if t != nil && t.id == id {
		return t.progress(), nil
	}
	return h.Store.Status(id)
}

func (h *Host) Cancel(id string) (any, error) {
	h.bg.mu.Lock()
	t := h.bg.current
	h.bg.mu.Unlock()
	if t == nil || t.id != id {
		return nil, errors.New("no such active background cull")
	}
	t.cancel()
	return obj{"id": id, "state": "cancel_requested"}, nil
}

func (b *background) stop() {
	b.mu.Lock()
	t := b.current
	b.closed = true
	b.mu.Unlock()
	if t != nil {
		t.cancel()
		<-t.done
	}
}

func (h *Host) backgroundTools() []Tool {
	id := obj{"type": "string", "pattern": "^[a-z0-9][a-z0-9_-]{0,63}$"}
	return []Tool{
		bind("photo_cull_start", "Start one background cull for large collections. Keep this session open and poll job_status until verified. Use a fresh ID for changed inputs.",
			obj{"id": id, "top": obj{"type": "integer", "minimum": 1, "maximum": 2000}}, nil,
			func(ctx context.Context, a CullArgs) (any, []byte, error) {
				v, e := h.Start(ctx, a.ID, a.Top)
				return v, nil, e
			}),
		bind("photo_cull_cancel", "Cancel the active background cull at a safe boundary. Poll job_status for the final state.",
			obj{"id": id}, nil, func(ctx context.Context, a JobArgs) (any, []byte, error) { v, e := h.Cancel(a.ID); return v, nil, e }),
	}
}
