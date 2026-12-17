package runtime

import (
	"context"
	"errors"
	"io"
	"testing"
	"time"
)

type fakeStream struct {
	acquired, released, clicks int
	lost, stale, failClick     bool
}

func (s *fakeStream) Acquire(_ context.Context, t string) error { s.acquired++; return nil }
func (s *fakeStream) Next(_ context.Context, n uint64) (LiveFrame, error) {
	if n == 1 && s.lost {
		return LiveFrame{}, io.EOF
	}
	if n > 0 {
		time.Sleep(time.Millisecond)
	}
	stamp := time.Now()
	if s.stale {
		stamp = stamp.Add(-time.Second)
	}
	return LiveFrame{Frame{"window/1", n + 1, stamp, true, false, true}, 100, 100, []byte{1}}, nil
}
func (s *fakeStream) Click(_ context.Context, t string, seq uint64, p Input) error {
	s.clicks++
	if s.failClick {
		return io.ErrClosedPipe
	}

	return nil
}
func (s *fakeStream) Release() error { s.released++; return nil }

func TestController(t *testing.T) {
	f := Facts{Authorized: true, Fresh: true, BudgetOK: true, UIAllowed: true, StreamReady: true}
	r := Request{Op: "ps.retouch"}
	click := func(ctx context.Context, frame LiveFrame) (*Input, error) {
		if frame.Meta.Sequence > 1 {
			return nil, nil
		}
		return &Input{1, 2}, nil
	}
	for _, tc := range []struct {
		s    fakeStream
		next string
	}{
		{fakeStream{}, "verify"}, {fakeStream{lost: true}, "reconcile"},
		{fakeStream{stale: true}, "handoff"}, {fakeStream{failClick: true}, "reconcile"},
	} {
		got, e := Control(context.Background(), r, f, "window/1", &tc.s, click)
		if got.Next != tc.next || tc.s.released != 1 || tc.s.clicks > 1 || (tc.next == "reconcile") != errors.Is(e, ErrLiveUnknown) {
			t.Fatal(tc, got, e)
		}
	}
	s := new(fakeStream)
	f.Available = []string{"mcp.photoshop"}
	if _, e := Control(context.Background(), r, f, "window/1", s, click); e == nil || s.acquired != 0 {
		t.Fatal("bypassed structured provider")
	}
	r = Request{Op: "publish.commit"}
	if _, e := Control(context.Background(), r, f, "window/1", s, click); e == nil || s.acquired != 0 {
		t.Fatal("missing grant accepted")
	}
}
