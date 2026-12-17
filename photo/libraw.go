package photo

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// Decoder is fixed by the operator. No source paths or flags come from the agent.
type Decoder struct{ exe string }

func NewDecoder(path string) (*Decoder, error) {
	p, err := exec.LookPath(path)
	if err != nil {
		return nil, err
	}
	p, err = filepath.Abs(p)
	if err != nil {
		return nil, err
	}
	return &Decoder{exe: p}, nil
}
func (d *Decoder) render(ctx context.Context, b []byte, ext string) (image.Image, error) {
	if d == nil {
		return nil, errors.New("no embedded JPEG and LibRaw disabled")
	}
	dir, err := os.MkdirTemp("", "creative-raw-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	name := "input" + ext
	if err = os.WriteFile(filepath.Join(dir, name), b, 0600); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, d.exe, "-w", "-o", "1", "-Z", "-", name)
	cmd.Dir = dir
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		return nil, err
	}
	img, e := parsePPM(out)
	if e != nil {
		cancel()
	}
	exit := cmd.Wait()
	if e != nil || exit != nil {
		return nil, fmt.Errorf("LibRaw decode failed: %w", errors.Join(e, exit))
	}
	return img, nil
}

// Parse the binary 8-bit RGB PPM emitted by dcraw_emu, with bounded allocation.
func parsePPM(src io.Reader) (image.Image, error) {
	r := bufio.NewReader(src)
	header, err := r.ReadSlice('\n')
	if err != nil || !bytes.Equal(bytes.TrimSpace(header), []byte("P6")) {
		return nil, errors.New("expected RGB P6")
	}
	size, err := r.ReadSlice('\n')
	if err != nil {
		return nil, err
	}
	var w, h int
	if _, err = fmt.Sscan(string(size), &w, &h); err != nil || w < 1 || h < 1 || w > 65535 || h > 65535 || w > MaxPixels/h {
		return nil, errors.New("invalid raw dimensions")
	}
	scale, err := r.ReadSlice('\n')
	if err != nil || string(bytes.TrimSpace(scale)) != "255" {
		return nil, errors.New("expected 8-bit RGB")
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	row := make([]byte, 3*w)
	for y := 0; y < h; y++ {
		if _, err = io.ReadFull(r, row); err != nil {
			return nil, err
		}
		for x := 0; x < w; x++ {
			o := 4 * (y*w + x)
			i := x * 3
			img.Pix[o] = row[i]
			img.Pix[o+1] = row[i+1]
			img.Pix[o+2] = row[i+2]
			img.Pix[o+3] = 255
		}
	}
	if _, err = r.ReadByte(); err != io.EOF {
		return nil, errors.New("unexpected trailing raw output")
	}
	return img, nil
}

func (d *Decoder) Open(ctx context.Context, root *os.Root, a Asset, develop bool) (image.Image, string, error) {
	b, _, err := readAsset(root, a.Path, a.SHA256)
	if err != nil {
		return nil, "", err
	}
	if a.Source == "libraw" || develop && a.Source == "embedded_jpeg" {
		if sourceKind(a.Path) != "embedded_jpeg" {
			return nil, "", errors.New("unknown RAW type")
		}
		im, err := d.render(ctx, b, filepath.Ext(a.Path))
		return im, "libraw", err
	}
	im, err := decodeSource(a.Path, b)
	return im, a.Source, err
}
