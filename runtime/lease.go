package runtime

import (
	"errors"
	"sync"
	"time"
)

// Frame is a host-side attestation. Rendered pixels or planner claims cannot supply it.
type Frame struct {
	Target     string
	Sequence   uint64
	Captured   time.Time
	Focused    bool
	Blocked    bool
	FeedbackOK bool
}

// Lease gates a single stream. A host must also enforce exclusive device ownership.
type Lease struct {
	mu            sync.Mutex
	target        string
	started, last time.Time
	sequence      uint64
	steps         int
	closed        bool
}

func NewLease(target string, now time.Time) *Lease { return &Lease{target: target, started: now} }

// Consume checks the frame immediately before a single input. Invalid frames revoke the lease.
func (l *Lease) Consume(f Frame, now time.Time) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return errors.New("lease closed")
	}
	if l.target == "" || l.target != f.Target || !f.Focused || f.Blocked ||
		now.Sub(l.started) >= 20*time.Second || l.steps >= 8 ||
		f.Captured.Before(l.started) || f.Captured.After(now) || now.Sub(f.Captured) > 500*time.Millisecond ||
		f.Sequence <= l.sequence || (l.steps > 0 && (!f.Captured.After(l.last) || !f.FeedbackOK)) {
		l.closed = true
		return errors.New("stream not aligned, revoke and release controls")
	}
	l.steps++
	l.last = now
	l.sequence = f.Sequence
	return nil
}
func (l *Lease) Close() { l.mu.Lock(); l.closed = true; l.mu.Unlock() }
