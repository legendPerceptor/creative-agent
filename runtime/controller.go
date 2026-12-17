package runtime

import (
	"context"
	"errors"
	"time"
)

// LiveFrame carries an immutable view of the bound window. Only the host
// supplies focus, sequence, capture time and action feedback.
type LiveFrame struct {
	Meta          Frame
	Width, Height int
	JPEG          []byte
}

// Input is deliberately limited to a single bounded pointer event.
type Input struct {
	X, Y int
}

// Stream is a future OS adapter. Acquire must claim exclusive input and
// restrict capture to the authorized window. Click must recheck live focus,
// geometry and binding immediately before injection. Release must drop held
// controls and stop capture even after cancellation.
type Stream interface {
	Acquire(context.Context, string) error
	Next(context.Context, uint64) (LiveFrame, error)
	Click(context.Context, string, uint64, Input) error
	Release() error
}

type Pilot func(context.Context, LiveFrame) (*Input, error)

type LiveResult struct {
	Steps int
	Next  string
}

var ErrLiveUnknown = errors.New("interactive effect unknown, reconcile before further input")

// Control is entered only on a trusted align decision. Each click requires
// post-input feedback. No final content verdict is inferred from UI success.
func Control(ctx context.Context, r Request, f Facts, target string, s Stream, decide Pilot) (result LiveResult, err error) {
	result.Next = "handoff"
	if target == "" || s == nil || decide == nil {
		return result, errors.New("target, stream and pilot required")
	}
	f.Aligned = false
	p, e := Route(r, f)
	if e != nil {
		return result, e
	}
	if p.Step != "align" || p.Provider != "ui.stream" || p.Observe != Live {
		return result, errors.New("route does not allow interactive fallback")
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	if e := s.Acquire(ctx, target); e != nil {
		return result, e
	}
	defer func() { err = errors.Join(err, s.Release()) }()
	lease := NewLease(target, time.Now())
	defer lease.Close()
	var seq uint64
	awaiting := false
	defer func() {
		if awaiting {
			result.Next = "reconcile"
			err = errors.Join(ErrLiveUnknown, err)
		}
	}()
	for {
		if e := ctx.Err(); e != nil {
			return result, e
		}
		frame, e := s.Next(ctx, seq)
		if e != nil {
			return result, e
		}
		meta := frame.Meta
		now := time.Now()
		if len(frame.JPEG) == 0 || frame.Width < 1 || frame.Height < 1 || meta.Target != target ||
			meta.Blocked || !meta.Focused || meta.Sequence <= seq || meta.Captured.After(now) ||
			now.Sub(meta.Captured) > 500*time.Millisecond || meta.Captured.Before(lease.started) ||
			awaiting && (!meta.FeedbackOK || !meta.Captured.After(lease.last)) {
			return result, errors.New("lost live frame alignment")
		}
		seq = meta.Sequence
		awaiting = false
		input, e := decide(ctx, frame)
		if e != nil {
			return result, e
		}
		if e := ctx.Err(); e != nil {
			return result, e
		}
		if input == nil {
			result.Next = "verify"
			return result, nil
		}
		if input.X < 0 || input.Y < 0 || input.X >= frame.Width || input.Y >= frame.Height {
			return result, errors.New("input outside authorized window")
		}
		if e = lease.Consume(meta, time.Now()); e != nil {
			return result, e
		}
		awaiting = true
		if e = s.Click(ctx, target, seq, *input); e != nil {
			return result, e
		}
		// Reject frames captured during the input call, even if delivered later.
		lease.last = time.Now()
		result.Steps++
	}
}
