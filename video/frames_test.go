package video

import (
	"context"
	rt "creative-runtime/runtime"
	"os"
	"testing"
)

func TestIntervals(t *testing.T) {
	for _, tc := range []struct {
		s     Span
		level rt.Level
		n     int
	}{
		{Span{7, 8, 1}, rt.Still, 1}, {Span{2, 11, 3}, rt.Sparse, 3}, {Span{5, 17, 1}, rt.Dense, 12},
	} {
		p, f, e := tc.s.Plan()
		if e != nil || p.Check != tc.level || len(f) != tc.n || f[0] != tc.s.Start || f[len(f)-1] >= tc.s.End {
			t.Fatal(tc, p, f, e)
		}
	}
	for _, s := range []Span{{-1, 2, 1}, {0, 2, 0}, {0, 13, 1}, {3, 3, 1}, {0, 2, 3}} {
		if _, _, err := s.Plan(); err == nil {
			t.Fatal(s)
		}
	}
}
func TestFFmpeg(t *testing.T) {
	path := os.Getenv("CREATIVE_TEST_VIDEO")
	if path == "" {
		t.Skip("supply 24-frame pattern")
	}
	s, err := Open(path, os.Getenv("CREATIVE_FFMPEG"))
	if err != nil {
		t.Fatal(err)
	}
	for _, span := range []Span{{5, 6, 1}, {0, 24, 3}, {4, 16, 1}} {
		ev, b, e := s.Sample(context.Background(), span)
		if e != nil || len(b) == 0 || ev.Revision != s.Digest {
			t.Fatal(ev, e)
		}
	}
	if _, _, e := s.Sample(context.Background(), Span{23, 25, 1}); e == nil {
		t.Fatal("accepted truncated range")
	}
}
