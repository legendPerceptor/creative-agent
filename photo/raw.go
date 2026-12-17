package photo

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/jpeg"
	"path"
	"strings"
)

func sourceKind(rel string) string {
	switch strings.ToLower(path.Ext(rel)) {
	case ".arw", ".nef", ".dng", ".cr2", ".cr3", ".raf", ".rw2", ".orf", ".pef", ".srw":
		return "embedded_jpeg"
	case ".jpg", ".jpeg", ".png":
		return "original"
	}
	return ""
}

// rawPreview reads only explicitly indexed JPEG previews in classic TIFF IFDs.
// No sensor decoding, maker-note interpretation or speculative byte scanning.
func rawPreview(b []byte) (image.Image, error) {
	bad := errors.New("no supported embedded JPEG preview")
	if len(b) < 8 {
		return nil, bad
	}
	var order binary.ByteOrder
	switch string(b[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return nil, bad
	}
	if order.Uint16(b[2:]) != 42 {
		return nil, bad
	}
	u32 := func(b []byte) int64 { return int64(order.Uint32(b)) }
	pending := []int64{u32(b[4:])}
	visited := map[int64]bool{}
	var best []byte
	area, orient, mainOrient := 0, 1, 1
	for len(pending) > 0 && len(visited) < 32 {
		off := pending[0]
		pending = pending[1:]
		if off < 8 || off > int64(len(b)-2) || visited[off] {
			continue
		}
		visited[off] = true
		n := int64(order.Uint16(b[off:]))
		if n > 1024 || off+2+12*n+4 > int64(len(b)) {
			continue
		}
		next := u32(b[off+2+12*n:])
		if next > 0 {
			pending = append(pending, next)
		}
		fields := map[uint16]int64{}
		for i := int64(0); i < n; i++ {
			entry := b[off+2+12*i:]
			tag, kind := order.Uint16(entry), order.Uint16(entry[2:])
			count := u32(entry[4:])
			v := u32(entry[8:])
			if tag == 330 && (kind == 4 || kind == 13) && count > 0 && count <= 32 {
				if count == 1 {
					pending = append(pending, v)
				} else if v+count*4 <= int64(len(b)) {
					for j := int64(0); j < count; j++ {
						pending = append(pending, u32(b[v+4*j:]))
					}
				}
			}
			if count == 1 && (kind == 3 || kind == 4) {
				if kind == 3 {
					v = int64(order.Uint16(entry[8:]))
				}
				fields[tag] = v
			}
		}
		rotation := int(fields[274])
		if rotation < 1 || rotation > 8 {
			rotation = mainOrient
		}
		if len(visited) == 1 {
			mainOrient = rotation
		}
		for _, pair := range [][2]uint16{{513, 514}, {273, 279}} {
			start, size := fields[pair[0]], fields[pair[1]]
			if start <= 0 || size < 4 || start+size > int64(len(b)) || size > 32<<20 {
				continue
			}
			data := b[start : start+size]
			cfg, err := jpeg.DecodeConfig(bytes.NewReader(data))
			if err != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > MaxPixels/cfg.Height {
				continue
			}
			if pixels := cfg.Width * cfg.Height; pixels > area {
				best = data
				area = pixels
				orient = rotation
			}
		}
	}
	if len(best) == 0 {
		return nil, bad
	}
	img, err := Decode(best)
	if err != nil {
		return nil, err
	}
	if orient > 1 && orientation(best) == 1 {
		img = oriented{img, orient}
	}
	return img, nil
}
