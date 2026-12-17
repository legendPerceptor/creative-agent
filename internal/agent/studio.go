package agent

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"creative-runtime/internal/journal"
	"creative-runtime/photo"
)

type PreviewArgs struct {
	Source  string `json:"source"`
	Asset   string `json:"asset"`
	Develop bool   `json:"develop"`
}

func (h *Host) Preview(ctx context.Context, a PreviewArgs) (any, []byte, error) {
	_, m, e := h.Collection(a.Source)
	if e != nil {
		return nil, nil, e
	}
	item, e := m.Find(a.Asset)
	if e != nil {
		return nil, nil, e
	}
	plan, e := local("photo.preview")
	if e != nil {
		return nil, nil, e
	}
	p, b, e := h.Decoder.Preview(ctx, h.Root, item, a.Develop, false)
	if e != nil {
		return nil, nil, e
	}
	report, e := verified(plan, Evidence{plan.Check, p.Source, p.Revision, "single preview, long edge up to 1600 px"}, p)
	return report, b, e
}

// ExportDesk writes an independent read-only snapshot, with full-size JPEG
// previews. This is opt-in because a large shoot is best reviewed on demand.
func (h *Host) ExportDesk(ctx context.Context, id, dir string) error {
	j, m, e := h.Collection(id)
	if e != nil {
		return e
	}
	if e = journal.Disjoint(h.input, dir); e != nil {
		return e
	}
	if e = journal.Disjoint(h.Store.Dir, dir); e != nil {
		return e
	}
	if e = os.Mkdir(dir, 0700); e != nil {
		return e
	}
	for _, a := range m.Assets {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		thumb, e := j.Read(a.Thumb)
		if e != nil {
			return e
		}
		if photo.Digest(thumb) != a.ThumbSHA256 {
			return errors.New("stale thumbnail")
		}
		if e = os.WriteFile(filepath.Join(dir, a.ID+".jpg"), thumb, 0600); e != nil {
			return e
		}
		_, full, e := h.Decoder.Preview(ctx, h.Root, a, false, true)
		if e != nil {
			return e
		}
		if e = os.WriteFile(filepath.Join(dir, a.ID+"-full.jpg"), full, 0600); e != nil {
			return e
		}
	}
	html, e := photo.Desk(m, false, false)
	if e != nil {
		return e
	}
	return os.WriteFile(filepath.Join(dir, "index.html"), html, 0600)
}

type Cached struct {
	b        []byte
	at       time.Time
	inputMod time.Time
	size     int64
}
type Desk struct {
	host   *Host
	page   []byte
	thumbs map[string]photo.Asset
	cache  map[string]*Cached
	gate   chan struct{}
	job    string
}

func (h *Host) Desk(id string) (*Desk, error) {
	j, m, e := h.Collection(id)
	if e != nil {
		return nil, e
	}
	page, e := photo.Desk(m, true, h.Decoder != nil)
	if e != nil {
		return nil, e
	}
	d := &Desk{host: h, page: page, job: j.Dir, thumbs: make(map[string]photo.Asset), cache: make(map[string]*Cached), gate: make(chan struct{}, 1)}
	for _, a := range m.Assets {
		d.thumbs[a.ID] = a
	}
	return d, nil
}

func (d *Desk) Read(ctx context.Context, name string) (string, []byte, error) {
	if name == "" {
		return "text/html; charset=utf-8", d.page, nil
	}
	if len(name) < 9 {
		return "", nil, os.ErrNotExist
	}
	a, ok := d.thumbs[name[:5]]
	if !ok {
		return "", nil, os.ErrNotExist
	}
	switch name[5:] {
	case ".jpg":
		b, e := os.ReadFile(filepath.Join(d.job, a.Thumb))
		if e != nil || photo.Digest(b) != a.ThumbSHA256 {
			return "", nil, errors.New("invalid thumbnail")
		}
		return "image/jpeg", b, nil
	case "-preview.jpg", "-full.jpg", "-raw.jpg":
	default:
		return "", nil, os.ErrNotExist
	}
	select {
	case d.gate <- struct{}{}:
	case <-ctx.Done():
		return "", nil, ctx.Err()
	}
	defer func() { <-d.gate }()
	local, e := filepath.Localize(a.Path)
	if e != nil {
		return "", nil, e
	}
	st, e := d.host.Root.Lstat(local)
	if e != nil || !st.Mode().IsRegular() {
		return "", nil, errors.New("missing original")
	}
	if v := d.cache[name]; v != nil {
		if !v.inputMod.Equal(st.ModTime()) || v.size != st.Size() {
			return "", nil, fmt.Errorf("changed source %s", a.ID)
		}
		v.at = time.Now()
		return "image/jpeg", v.b, nil
	}
	_, b, e := d.host.Decoder.Preview(ctx, d.host.Root, a, name[5:] == "-raw.jpg", name[5:] != "-preview.jpg")
	if e != nil {
		return "", nil, e
	}
	// LRU of compressed outputs. Only a single full decoder is active at a time.
	if len(b) <= 64<<20 {
		for {
			total := len(b)
			oldest := ""
			for k, v := range d.cache {
				total += len(v.b)
				if oldest == "" || v.at.Before(d.cache[oldest].at) {
					oldest = k
				}
			}
			if total <= 64<<20 && len(d.cache) < 20 {
				break
			}
			delete(d.cache, oldest)
		}
		d.cache[name] = &Cached{b, time.Now(), st.ModTime(), st.Size()}
	}
	return "image/jpeg", b, nil
}
