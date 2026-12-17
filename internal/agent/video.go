package agent

import (
	"context"
	"creative-runtime/video"
)

func (h *Host) EnableVideo(path, ffmpeg string) error {
	src, err := video.Open(path, ffmpeg)
	if err == nil {
		h.video = src
	}
	return err
}

func (h *Host) videoTools() []Tool {
	if h.video == nil {
		return nil
	}
	number := func(lo int) obj { return obj{"type": "integer", "minimum": lo, "maximum": 10000000} }
	return []Tool{bind("video_sample", "Inspect the prebound video. Zero-based [start,end), integer stride, at most 12 frames. Use end=start+1 for a still. No audio or timestamps.",
		obj{"start": number(0), "end": number(1), "stride": number(1)}, nil,
		func(ctx context.Context, a video.Span) (any, []byte, error) { return h.video.Sample(ctx, a) })}
}
