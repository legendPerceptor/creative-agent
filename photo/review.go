package photo

import (
	"bytes"
	_ "embed"
	"errors"
	"html/template"
	"image"
	"image/color"
	"image/draw"
	"os"
)

//go:embed review.html
var reviewHTML string

func Review(m Manifest) ([]byte, error) {
	t, err := template.New("review").Parse(reviewHTML)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err = t.Execute(&buf, m); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

type Selection struct {
	Marks    map[string]string `json:"marks,omitempty"`
	Stars    map[string]int    `json:"stars,omitempty"`
	Revision string            `json:"revision"`
	IDs      []string          `json:"ids"`
}
type Chosen struct {
	Stars  int    `json:"stars,omitempty"`
	ID     string `json:"id"`
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

func Choose(m Manifest, s Selection) ([]Chosen, error) {
	if s.Revision != m.Revision {
		return nil, errors.New("selection is for a different collection revision")
	}
	if len(s.IDs) == 0 || len(s.IDs) > len(m.Assets) {
		return nil, errors.New("empty or oversized selection")
	}
	seen := map[string]bool{}
	var chosen []Chosen
	for _, id := range s.IDs {
		a, err := m.Find(id)
		if err != nil {
			return nil, err
		}
		if seen[id] {
			return nil, errors.New("duplicate ID")
		}
		seen[id] = true
		chosen = append(chosen, Chosen{ID: id, Path: a.Path, SHA256: a.SHA256, Stars: s.Stars[id]})
	}
	for id, n := range s.Stars {
		if _, e := m.Find(id); e != nil || n < 0 || n > 5 {
			return nil, errors.New("unknown asset or invalid star rating")
		}
	}
	for id, mark := range s.Marks {
		if _, e := m.Find(id); e != nil || (mark != "keep" && mark != "reject" && mark != "none") || seen[id] != (mark == "keep") {
			return nil, errors.New("invalid or contradictory decision")
		}
	}
	return chosen, nil
}

// Sheet returns an ordered contact sheet. IDs are returned as separate text to the agent.
func Sheet(root *os.Root, items []Asset) ([]byte, error) {
	if len(items) == 0 || len(items) > 12 {
		return nil, errors.New("sheet needs 1..12 images")
	}
	cols := min(len(items), 4)
	const cell = 360
	out := image.NewRGBA(image.Rect(0, 0, cols*cell, cell*((len(items)+cols-1)/cols)))
	draw.Draw(out, out.Bounds(), image.NewUniform(color.RGBA{24, 25, 26, 255}), image.Point{}, draw.Src)
	for i, a := range items {
		im, _, err := load(root, a.Thumb, a.ThumbSHA256)
		if err != nil {
			return nil, err
		}
		thumb := Resize(im, cell-6)
		w, h := thumb.Bounds().Dx(), thumb.Bounds().Dy()
		pt := image.Pt((i%cols)*cell+(cell-w)/2, (i/cols)*cell+(cell-h)/2)
		draw.Draw(out, thumb.Bounds().Add(pt), thumb, image.Point{}, draw.Src)
	}
	return JPEG(out, 90)
}

//go:embed studio.html
var studioHTML string

func Desk(m Manifest, live, raw bool) ([]byte, error) {
	t, err := template.New("desk").Parse(studioHTML)
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	err = t.Execute(&b, struct {
		Data      Manifest
		Live, Raw bool
	}{m, live, raw})
	return b.Bytes(), err
}
