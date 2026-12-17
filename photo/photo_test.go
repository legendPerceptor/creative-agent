package photo

import (
	"bytes"
	"image"
	"image/color"
	"testing"
)

func TestOrientation(t *testing.T) {
	b := []byte{255, 216, 255, 225, 0, 34, 'E', 'x', 'i', 'f', 0, 0, 'I', 'I', 42, 0, 8, 0, 0, 0, 1, 0, 18, 1, 3, 0, 1, 0, 0, 0, 6, 0, 0, 0, 0, 0, 0, 0}
	if orientation(b) != 6 {
		t.Fatal(orientation(b))
	}
	for i := range b {
		orientation(b[:i])
	}
	im := image.NewRGBA(image.Rect(0, 0, 3, 2))
	im.SetRGBA(0, 1, color.RGBA{255, 0, 0, 255})
	rot := oriented{im, 6}
	if rot.Bounds() != image.Rect(0, 0, 2, 3) || pixel(rot.At(0, 0)).R != 255 {
		t.Fatal("rotation")
	}
}

func TestReviewEscaping(t *testing.T) {
	html, err := Review(Manifest{Assets: []Asset{{Path: "</script><script>alert(1)</script>"}}})
	if err != nil || bytes.Contains(html, []byte("<script>alert(")) {
		t.Fatal(err)
	}
}

func TestSettings(t *testing.T) {
	r := Recipe{Exposure: 0.35, Highlights: -40}
	b, err := r.XMP()
	if err != nil || !bytes.Contains(b, []byte(`crs:Exposure2012="+0.35"`)) {
		t.Fatal(string(b), err)
	}
	r.Contrast = 200
	if _, e := r.XMP(); e == nil {
		t.Fatal("unbounded recipe")
	}
}

func FuzzJPEGOrientation(f *testing.F) {
	f.Add([]byte{255, 216, 255, 225, 0, 2})
	f.Fuzz(func(t *testing.T, b []byte) {
		if n := orientation(b); n < 1 || n > 8 {
			t.Fatal(n)
		}
	})
}
