// Package video samples presentation-order decoded frames from an operator-bound file.
package video

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"creative-runtime/photo"
	rt "creative-runtime/runtime"
)

type Source struct {
	file, decoder string
	Digest        string
}
type Span struct {
	Start  int `json:"start"`
	End    int `json:"end"`
	Stride int `json:"stride"`
}

func (s Span) Plan() (rt.Plan, []int, error) {
	if s.Start < 0 || s.End <= s.Start || s.End > 10_000_000 || s.Stride < 1 || s.Stride > 10_000_000 {
		return rt.Plan{}, nil, errors.New("expected 0 <= start < end <= 10000000, positive stride")
	}
	count := (s.End-s.Start-1)/s.Stride + 1
	if count > 12 {
		return rt.Plan{}, nil, errors.New("maximum 12 frames, split the interval")
	}
	if count == 1 && s.End-s.Start != 1 {
		return rt.Plan{}, nil, errors.New("single-frame queries require end=start+1")
	}
	op := "video.review"
	switch {
	case count == 1:
		op = "video.frame"
	case s.Stride == 1:
		op = "video.motion"
	}
	p, err := rt.Route(rt.Request{Op: op}, rt.Facts{Available: []string{"local.frames"}, Authorized: true, Fresh: true, BudgetOK: true})
	if err != nil || p.Step != "execute" {
		return p, nil, errors.New("frame provider unavailable")
	}
	frames := make([]int, count)
	for i := range frames {
		frames[i] = s.Start + i*s.Stride
	}
	return p, frames, nil
}

func digest(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", errors.New("expected regular video")
	}
	h := sha256.New()
	if _, err = io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
func Open(file, decoder string) (*Source, error) {
	path, err := filepath.Abs(file)
	if err != nil {
		return nil, err
	}
	path, err = filepath.EvalSymlinks(path)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("expected a regular video")
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".mp4", ".mov", ".m4v", ".avi", ".mkv", ".webm":
	default:
		return nil, errors.New("unsupported container")
	}
	exe, err := exec.LookPath(decoder)
	if err != nil {
		return nil, err
	}
	exe, err = filepath.Abs(exe)
	if err != nil {
		return nil, err
	}
	sha, err := digest(path)
	if err != nil {
		return nil, err
	}
	return &Source{path, exe, sha}, nil
}

type Evidence struct {
	Plan        rt.Plan  `json:"plan"`
	Level       rt.Level `json:"level"`
	Revision    string   `json:"revision"`
	Frames      []int    `json:"frames"`
	Coordinates string   `json:"coordinates"`
	Columns     int      `json:"columns"`
	SHA256      string   `json:"sha256"`
}

type shortLog struct{ b bytes.Buffer }

func (l *shortLog) Write(b []byte) (int, error) {
	n := min(len(b), 4096-l.b.Len())
	if n > 0 {
		l.b.Write(b[:n])
	}
	return len(b), nil
}

func (s *Source) Sample(ctx context.Context, span Span) (Evidence, []byte, error) {
	var e Evidence
	p, frames, err := span.Plan()
	if err != nil {
		return e, nil, err
	}
	before, err := digest(s.file)
	if err != nil {
		return e, nil, err
	}
	if before != s.Digest {
		return e, nil, errors.New("video changed, rebind before observing")
	}
	dir, err := os.MkdirTemp("", "creative-frames-")
	if err != nil {
		return e, nil, err
	}
	defer os.RemoveAll(dir)
	edge := 480
	if len(frames) == 1 {
		edge = 1280
	}
	filter := fmt.Sprintf(`select=between(n\,%d\,%d)*not(mod(n-%d\,%d)),scale=w='min(iw,%d)':h='min(ih,%d)':force_original_aspect_ratio=decrease`,
		span.Start, span.End-1, span.Start, span.Stride, edge, edge)
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	// Only integers and host-controlled paths reach the process, never a shell.
	cmd := exec.CommandContext(ctx, s.decoder, "-nostdin", "-hide_banner", "-loglevel", "error", "-xerror",
		"-protocol_whitelist", "file", "-format_whitelist", "mov,matroska,avi", "-i", s.file,
		"-map", "0:v:0", "-an", "-sn", "-dn", "-vf", filter, "-vsync", "0", "-frames:v", fmt.Sprint(len(frames)),
		"-c:v", "png", "-threads", "1", "-n", "frame-%03d.png")
	cmd.Dir = dir
	var log shortLog
	cmd.Stderr = &log
	if err := cmd.Run(); err != nil {
		return e, nil, fmt.Errorf("frame decoding failed: %w %.500s", err, log.b.String())
	}
	var cells []image.Image
	w, h := 0, 0
	for i := range frames {
		data, err := os.ReadFile(filepath.Join(dir, fmt.Sprintf("frame-%03d.png", i+1)))
		if err != nil {
			return e, nil, fmt.Errorf("incomplete coverage at frame %d", frames[i])
		}
		im, err := photo.Decode(data)
		if err != nil {
			return e, nil, err
		}
		if max(im.Bounds().Dx(), im.Bounds().Dy()) > edge {
			return e, nil, errors.New("oversize frame")
		}
		w = max(w, im.Bounds().Dx())
		h = max(h, im.Bounds().Dy())
		cells = append(cells, im)
	}
	after, err := digest(s.file)
	if err != nil || after != s.Digest {
		return e, nil, errors.New("video changed during observation")
	}
	cols := min(4, len(frames))
	rows := (len(frames) + cols - 1) / cols
	sheet := image.NewRGBA(image.Rect(0, 0, cols*(w+2)-2, rows*(h+2)-2))
	draw.Draw(sheet, sheet.Bounds(), image.NewUniform(color.RGBA{12, 13, 14, 255}), image.Point{}, draw.Src)
	for i, cell := range cells {
		pt := image.Pt(i%cols*(w+2), i/cols*(h+2))
		draw.Draw(sheet, cell.Bounds().Add(pt), cell, image.Point{}, draw.Src)
	}
	b, err := photo.JPEG(sheet, 94)
	if err != nil {
		return e, nil, err
	}
	e = Evidence{p, p.Check, s.Digest, frames, "zero-based decoded presentation order, row major, no audio or PTS", cols, photo.Digest(b)}
	return e, b, nil
}
