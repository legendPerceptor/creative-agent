package journal

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
)

func TestClaim(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var count atomic.Int32
	var wg sync.WaitGroup
	run := func(j Job) (any, error) { count.Add(1); return "ok", nil }
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			st, err := s.Run("once", "test", 1, run)
			if err != nil || (st.State != "verified" && st.State != "in_flight_or_unknown") {
				t.Error(st, err)
			}
		}()
	}
	wg.Wait()
	if count.Load() != 1 {
		t.Fatal(count.Load())
	}
	if _, err := s.Run("once", "test", 2, run); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	if _, err := s.Run("../outside", "test", 1, run); err == nil {
		t.Fatal("traversal")
	}
	dir := filepath.Join(s.Dir, "job-crash")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	st, err := s.Run("crash", "test", 1, run)
	if err != nil || st.State != "in_flight_or_unknown" || count.Load() != 1 {
		t.Fatal(st, count.Load(), err)
	}
}

func TestDisjoint(t *testing.T) {
	d := t.TempDir()
	a := filepath.Join(d, "a")
	if err := os.Mkdir(a, 0700); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{a, d, filepath.Join(a, "nested", "work")} {
		if Disjoint(a, bad) == nil {
			t.Fatal(bad)
		}
	}
	if err := Disjoint(a, filepath.Join(d, "work")); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(d, "alias")
	if os.Symlink(a, alias) == nil && Disjoint(a, filepath.Join(alias, "work")) == nil {
		t.Fatal("alias accepted")
	}
}
