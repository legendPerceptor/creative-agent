package photo

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPPM(t *testing.T) {
	for _, v := range []string{"P5\n1 1\n255\nX", "P6\n20 20\n255\nX", "P6\n64000000 10\n255\n", "P6\n1 1\n65535\n123"} {
		if _, e := parsePPM(strings.NewReader(v)); e == nil {
			t.Fatal(v)
		}
	}
	img, e := parsePPM(strings.NewReader("P6\n2 1\n255\n\n12345"))
	if e != nil || img.Bounds().Dx() != 2 || pixel(img.At(0, 0)).R != 10 {
		t.Fatal(e)
	}
}
func TestLibRaw(t *testing.T) {
	path := os.Getenv("CREATIVE_TEST_DNG")
	if path == "" {
		t.Skip("synthetic DNG not configured")
	}
	d, e := NewDecoder("dcraw_emu")
	if e != nil {
		t.Fatal(e)
	}
	b, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	r, e := os.OpenRoot(filepath.Dir(path))
	if e != nil {
		t.Fatal(e)
	}
	defer r.Close()
	a := Asset{Path: filepath.Base(path), ID: "P0001", Source: "embedded_jpeg", SHA256: Digest(b)}
	p, _, e := d.Preview(context.Background(), r, a, true, true)
	if e != nil || p.Width != 960 || p.Height != 640 || p.Source != "libraw" {
		t.Fatal(p, e)
	}
}
