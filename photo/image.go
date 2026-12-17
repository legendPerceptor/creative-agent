// Package photo reads a bounded local photo collection without modifying originals.
package photo

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path/filepath"
)

const MaxBytes = 96 << 20
const MaxPixels = 64_000_000

func Digest(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

func readAsset(root *os.Root, rel, expected string) ([]byte, string, error) {
	name, err := filepath.Localize(rel)
	if err != nil {
		return nil, "", err
	}
	info, err := root.Lstat(name)
	if err != nil {
		return nil, "", err
	}
	if !info.Mode().IsRegular() || info.Size() > MaxBytes {
		return nil, "", errors.New("not a regular file within size limit")
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, "", err
	}
	defer f.Close()
	b := make([]byte, info.Size()+1)
	n, err := io.ReadFull(f, b)
	if n != int(info.Size()) {
		return nil, "", errors.New("asset size changed")
	}
	b = b[:n]
	if err == io.EOF || err == io.ErrUnexpectedEOF {
		err = nil
	}
	if err != nil {
		return nil, "", err
	}
	if len(b) > MaxBytes {
		return nil, "", errors.New("file too large")
	}
	digest := Digest(b)
	if expected != "" && digest != expected {
		return nil, "", errors.New("stale asset, rerun culling")
	}
	return b, digest, nil
}
func load(root *os.Root, rel, expected string) (image.Image, string, error) {
	b, digest, err := readAsset(root, rel, expected)
	if err != nil {
		return nil, "", err
	}
	im, err := decodeSource(rel, b)
	return im, digest, err
}
func decodeSource(rel string, b []byte) (image.Image, error) {
	if sourceKind(rel) == "embedded_jpeg" {
		return rawPreview(b)
	}
	return Decode(b)
}

func Decode(b []byte) (image.Image, error) {
	cfg, kind, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	if (kind != "jpeg" && kind != "png") || cfg.Height <= 0 || cfg.Width <= 0 || cfg.Height > MaxPixels/cfg.Width || cfg.Width > 65535 || cfg.Height > 65535 {
		return nil, errors.New("unsupported format or pixel limit exceeded")
	}
	img, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	if kind == "jpeg" {
		o := orientation(b)
		if o > 1 {
			return oriented{img, o}, nil
		}
	}
	return img, nil
}

// Parse JPEG APP1/IFD0 orientation only. Malformed tags fall back to stored orientation.
func orientation(b []byte) int {
	if len(b) < 4 || b[0] != 0xff || b[1] != 0xd8 {
		return 1
	}
	for i := 2; i+4 <= len(b) && b[i] == 0xff; {
		tag := b[i+1]
		if tag == 0xda || tag == 0xd9 {
			break
		}
		if tag == 0xff {
			i++
			continue
		}
		size := int(binary.BigEndian.Uint16(b[i+2:]))
		if size < 2 || size > len(b)-i-2 {
			break
		}
		data := b[i+4 : i+2+size]
		i += 2 + size
		if tag != 0xe1 || len(data) < 14 || string(data[:6]) != "Exif\x00\x00" {
			continue
		}
		t := data[6:]
		var order binary.ByteOrder
		switch string(t[:2]) {
		case "II":
			order = binary.LittleEndian
		case "MM":
			order = binary.BigEndian
		default:
			continue
		}
		if order.Uint16(t[2:]) != 42 {
			continue
		}
		off := int64(order.Uint32(t[4:]))
		if off < 8 || off > int64(len(t)-2) {
			continue
		}
		n := int(order.Uint16(t[off:]))
		entries := t[off+2:]
		for j := 0; j < n && len(entries) >= 12; j++ {
			if order.Uint16(entries) == 274 && order.Uint16(entries[2:]) == 3 && order.Uint32(entries[4:]) == 1 {
				val := int(order.Uint16(entries[8:]))
				if val >= 1 && val <= 8 {
					return val
				}
			}
			entries = entries[12:]
		}
	}
	return 1
}

type oriented struct {
	image.Image
	o int
}

func (i oriented) Bounds() image.Rectangle {
	b := i.Image.Bounds()
	if i.o >= 5 {
		return image.Rect(0, 0, b.Dy(), b.Dx())
	}
	return b
}
func (i oriented) At(x, y int) color.Color {
	w, h := i.Image.Bounds().Dx()-1, i.Image.Bounds().Dy()-1
	switch i.o {
	case 2:
		x = w - x
	case 3:
		x, y = w-x, h-y
	case 4:
		y = h - y
	case 5:
		x, y = y, x
	case 6:
		x, y = y, h-x
	case 7:
		x, y = w-y, h-x
	case 8:
		x, y = w-y, x
	}
	return i.Image.At(x, y)
}

func pixel(c color.Color) color.RGBA {
	r, g, b, a := c.RGBA()
	bg := (65535 - a) / 2
	return color.RGBA{uint8((r + bg) >> 8), uint8((g + bg) >> 8), uint8((b + bg) >> 8), 255}
}

// Downsample using up to 4x4 subpixel samples per output pixel.
func Resize(img image.Image, edge int) *image.RGBA {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	div := max(w, h, edge)
	dw, dh := max(1, w*edge/div), max(1, h*edge/div)
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	n := min(4, (div+edge-1)/edge)
	for y := 0; y < dh; y++ {
		for x := 0; x < dw; x++ {
			r, g, bl := 0, 0, 0
			for dy := 0; dy < n; dy++ {
				for dx := 0; dx < n; dx++ {
					px := b.Min.X + int(int64(2*(x*n+dx)+1)*int64(w)/int64(2*n*dw))
					py := b.Min.Y + int(int64(2*(y*n+dy)+1)*int64(h)/int64(2*n*dh))
					c := pixel(img.At(px, py))
					r += int(c.R)
					g += int(c.G)
					bl += int(c.B)
				}
			}
			dst.SetRGBA(x, y, color.RGBA{uint8(r / (n * n)), uint8(g / (n * n)), uint8(bl / (n * n)), 255})
		}
	}
	return dst
}

func JPEG(img image.Image, quality int) ([]byte, error) {
	var buf bytes.Buffer
	err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: quality})
	return buf.Bytes(), err
}

func Region(root *os.Root, a Asset, x, y, w, h int) ([]byte, error) {
	return (*Decoder)(nil).Region(context.Background(), root, a, x, y, w, h, false)
}
func (d *Decoder) Region(ctx context.Context, root *os.Root, a Asset, x, y, w, h int, develop bool) ([]byte, error) {
	if develop && a.Source == "original" {
		return nil, errors.New("RAW required")
	}
	if x < 0 || y < 0 || w < 1 || h < 1 || w > 1600 || h > 1600 || !develop && (x > a.Width-w || y > a.Height-h) {
		return nil, fmt.Errorf("region must be inside %dx%d and at most 1600x1600", a.Width, a.Height)
	}
	img, _, err := d.Open(ctx, root, a, develop)
	if err != nil {
		return nil, err
	}
	if x > img.Bounds().Dx()-w || y > img.Bounds().Dy()-h {
		return nil, errors.New("ROI outside developed image")
	}
	if !develop && (img.Bounds().Dx() != a.Width || img.Bounds().Dy() != a.Height) {
		return nil, errors.New("dimension mismatch")
	}
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for j := 0; j < h; j++ {
		for i := 0; i < w; i++ {
			out.SetRGBA(i, j, pixel(img.At(x+i, y+j)))
		}
	}
	return JPEG(out, 96)
}

func Check(root *os.Root, a Chosen) error {
	path, err := filepath.Localize(a.Path)
	if err != nil {
		return err
	}
	info, err := root.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() > MaxBytes {
		return errors.New("asset is not a regular bounded file")
	}
	f, err := root.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	if _, err = io.Copy(h, io.LimitReader(f, MaxBytes+1)); err != nil {
		return err
	}
	if hex.EncodeToString(h.Sum(nil)) != a.SHA256 {
		return fmt.Errorf("%s changed after review", a.ID)
	}
	return nil
}
