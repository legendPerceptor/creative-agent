package main

import (
	"context"
	"errors"
	"flag"
	"os"

	"creative-runtime/video"
)

func frames(ctx context.Context, args []string) error {
	f := flag.NewFlagSet("frames", flag.ContinueOnError)
	movie := f.String("video", "", "operator-selected video")
	ff := f.String("ffmpeg", "ffmpeg", "FFmpeg executable")
	out := f.String("out", "", "new JPEG path")
	var span video.Span
	f.IntVar(&span.Start, "start", 0, "first decoded frame")
	f.IntVar(&span.End, "end", 1, "exclusive end")
	f.IntVar(&span.Stride, "stride", 1, "frame stride")
	if err := f.Parse(args); err != nil {
		return err
	}
	if *movie == "" || *out == "" || f.NArg() > 0 {
		return errors.New("expected video and out paths")
	}
	src, err := video.Open(*movie, *ff)
	if err != nil {
		return err
	}
	e, b, err := src.Sample(ctx, span)
	if err != nil {
		return err
	}
	file, err := os.OpenFile(*out, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, e1 := file.Write(b)
	if err = errors.Join(e1, file.Close()); err != nil {
		return err
	}
	return printJSON(e)
}
