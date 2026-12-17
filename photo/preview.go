package photo

import (
	"context"
	"errors"
	"os"
)

// Preview describes the actual pixels supplied, including whether a JPEG
// embedded in a RAW or the sensor data was used.
type Preview struct {
	Asset        string `json:"asset"`
	Source       string `json:"source"`
	Revision     string `json:"revision"`
	Width        int    `json:"width"`
	Height       int    `json:"height"`
	RenderWidth  int    `json:"render_width"`
	RenderHeight int    `json:"render_height"`
}

func (d *Decoder) Preview(ctx context.Context, root *os.Root, a Asset, develop, full bool) (Preview, []byte, error) {
	var p Preview
	if develop && a.Source == "original" {
		return p, nil, errors.New("RAW development needs a RAW asset")
	}
	im, source, e := d.Open(ctx, root, a, develop)
	if e != nil {
		return p, nil, e
	}
	if ctx.Err() != nil {
		return p, nil, ctx.Err()
	}
	bounds := im.Bounds()
	if !develop && (bounds.Dx() != a.Width || bounds.Dy() != a.Height) {
		return p, nil, errors.New("decoder geometry changed")
	}
	quality := 96
	if !full {
		im = Resize(im, 1600)
		quality = 90
	}
	b, e := JPEG(im, quality)
	p = Preview{a.ID, source, a.SHA256, bounds.Dx(), bounds.Dy(), im.Bounds().Dx(), im.Bounds().Dy()}
	return p, b, e
}
