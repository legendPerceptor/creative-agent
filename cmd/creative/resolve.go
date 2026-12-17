package main

import (
	"context"
	"errors"
	"flag"
	"os"
	"time"

	"creative-runtime/bridge"
	"creative-runtime/photo"
)

func resolve(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("resolve", flag.ContinueOnError)
	mode := fs.String("mode", "discover", "discover, inspect or frame")
	target := fs.String("timeline", "", "timeline ID for frame")
	frame := fs.Int("frame", -1, "absolute frame")
	out := fs.String("out", "", "new JPEG file")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *mode != "discover" && *mode != "inspect" && *mode != "frame" {
		return errors.New("unknown mode")
	}
	if *mode == "frame" && (*target == "" || *out == "" || *frame < 0) {
		return errors.New("timeline, frame and out required")
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	c, d, err := bridge.Connect(ctx, fs.Args())
	if err != nil {
		return err
	}
	defer c.Close()
	if *mode == "discover" {
		return printJSON(d)
	}
	p, err := d.Plan(*mode == "frame")
	if err != nil {
		return err
	}
	if *mode == "inspect" {
		tl, err := c.Inspect()
		if err != nil {
			return err
		}
		return printJSON(map[string]any{"plan": p, "timeline": tl})
	}
	if _, err := os.Lstat(*out); !os.IsNotExist(err) {
		return errors.New("choose a new output path")
	}
	tl, b, err := c.Capture(*target, *frame)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(*out, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, e := f.Write(b)
	if err = errors.Join(e, f.Close()); err != nil {
		return err
	}
	return printJSON(map[string]any{"plan": p, "timeline": tl, "frame": *frame, "sha256": photo.Digest(b), "path": *out})
}
