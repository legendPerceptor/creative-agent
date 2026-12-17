package runtime

import (
	"testing"
	"time"
)

func TestRouting(t *testing.T) {
	f := Facts{Available: []string{"mcp.resolve"}, Fresh: true, BudgetOK: true, Authorized: true, StreamReady: true, UIAllowed: true, Aligned: true}
	for _, tc := range []struct {
		r     Request
		want  string
		level Level
	}{
		{Request{Op: "video.fade"}, "execute", State},
		{Request{Op: "video.fade", Phase: "ack"}, "verify", Dense},
		{Request{Op: "video.fade", Phase: "unknown"}, "reconcile", State},
		{Request{Op: "video.fade", Phase: "unsupported_no_effect", FailedProvider: "mcp.resolve"}, "ui_step", Live},
		{Request{Op: "video.fade", Phase: "failed"}, "replan", State},
		{Request{Op: "photo.cull"}, "handoff", State},
		{Request{Op: "publish.commit"}, "wait", State},
		{Request{Op: "publish.draft"}, "wait", State},
	} {
		p, e := Route(tc.r, f)
		if e != nil || p.Step != tc.want || p.Observe != tc.level {
			t.Errorf("%+v: %+v / %v", tc.r, p, e)
		}
	}
	f.Aligned = false
	p, _ := Route(Request{Op: "ps.duplicate"}, f)
	if p.Step != "align" {
		t.Fatal(p)
	}
	f.BudgetOK = false
	p, _ = Route(Request{Op: "video.fade"}, f)
	if p.Step != "pause" {
		t.Fatal(p)
	}
}

func TestRoutingInvariants(t *testing.T) {
	for _, op := range Catalog() {
		for mask := 0; mask < 128; mask++ {
			f := Facts{Available: op.Providers, Authorized: mask&1 > 0, Fresh: mask&2 > 0, BudgetOK: mask&4 > 0,
				GrantMatched: mask&8 > 0, UIAllowed: mask&16 > 0, StreamReady: mask&32 > 0, Aligned: mask&64 > 0}
			for _, phase := range []string{"new", "unknown", "ack", "in_flight", "verified"} {
				p, err := Route(Request{Op: op.Name, Phase: phase}, f)
				if err != nil || p.Observe == Live || p.Check < op.Minimum {
					t.Fatal(op, phase, p, err)
				}
				if p.Step == "execute" && (!f.Authorized || !f.Fresh || !f.BudgetOK || phase != "new" ||
					((op.Effect == "commit" || op.Effect == "upload") && !f.GrantMatched)) {
					t.Fatal(op, f, p)
				}
			}
		}
	}
}

func TestObservation(t *testing.T) {
	for _, tc := range []struct {
		o    Observation
		step string
		l    Level
	}{
		{Observation{Dense, State, "pass", true, true}, "observe", Dense},
		{Observation{Sparse, Sparse, "insufficient", true, true}, "observe", Dense},
		{Observation{Dense, Dense, "insufficient", true, true}, "review", State},
		{Observation{Still, Still, "stale", true, true}, "refresh", Still},
		{Observation{Still, Still, "fail", true, true}, "replan", State},
		{Observation{Still, Still, "pass", true, false}, "accept", State},
		{Observation{Dense, Still, "insufficient", true, false}, "pause", State},
	} {
		s, l, e := Next(tc.o)
		if e != nil || s != tc.step || l != tc.l {
			t.Fatal(tc, s, l, e)
		}
	}
}

func TestStreamLease(t *testing.T) {
	now := time.Now()
	f := Frame{"editor:1", 1, now, true, false, true}
	l := NewLease(f.Target, now)
	if l.Consume(f, now) != nil || l.Consume(f, now) == nil {
		t.Fatal("replayed frame accepted")
	}
	f.Captured = now.Add(time.Millisecond)
	f.Sequence++
	if l.Consume(f, f.Captured) == nil {
		t.Fatal("revoked lease reused")
	}
	for _, mutate := range []func(*Frame){
		func(f *Frame) { f.Focused = false }, func(f *Frame) { f.Target = "other" }, func(f *Frame) { f.Blocked = true },
		func(f *Frame) { f.Captured = now.Add(-time.Second) }, func(f *Frame) { f.Captured = now.Add(time.Hour) },
	} {
		bad := f
		mutate(&bad)
		if NewLease(f.Target, now).Consume(bad, f.Captured) == nil {
			t.Fatal(bad)
		}
	}
	l = NewLease(f.Target, now)
	for i := 0; i < 9; i++ {
		f.Captured = f.Captured.Add(time.Millisecond)
		f.Sequence++
		if (l.Consume(f, f.Captured) == nil) != (i < 8) {
			t.Fatal(i)
		}
	}
}
