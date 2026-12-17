// Package agent binds a local collection to a small allowlist of executable tools.
package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"creative-runtime/bridge"
	"creative-runtime/internal/journal"
	"creative-runtime/photo"
	rt "creative-runtime/runtime"
	"creative-runtime/video"
)

type Host struct {
	Decoder       *photo.Decoder
	bg            background
	resolveItems  bool
	editTimeline  string
	resolve       []string
	resolveFrames bool
	video         *video.Source
	ps            *bridge.Exchange
	Root          *os.Root
	Store         journal.Store
	input         string
}

func Open(input, work string) (*Host, error) {
	if input == "" || work == "" {
		return nil, errors.New("input and work required")
	}
	if err := journal.Disjoint(input, work); err != nil {
		return nil, err
	}
	input, err := filepath.Abs(input)
	if err != nil {
		return nil, err
	}
	input, err = filepath.EvalSymlinks(input)
	if err != nil {
		return nil, err
	}
	r, err := os.OpenRoot(input)
	if err != nil {
		return nil, err
	}
	store, err := journal.Open(work)
	if err != nil {
		r.Close()
		return nil, err
	}
	return &Host{Root: r, Store: store, input: input}, nil
}
func (h *Host) Close() error {
	h.bg.stop()
	if h.Root == nil {
		return nil
	}
	return h.Root.Close()
}
func OpenStandalone(work string) (*Host, error) {
	store, err := journal.Open(work)
	if err != nil {
		return nil, err
	}
	return &Host{Store: store}, nil
}

type Evidence struct {
	Level    rt.Level `json:"level"`
	Source   string   `json:"source"`
	Revision string   `json:"revision"`
	Coverage string   `json:"coverage"`
}
type Report struct {
	Plan     rt.Plan  `json:"plan"`
	Evidence Evidence `json:"evidence"`
	Value    any      `json:"value"`
}

func local(op string) (rt.Plan, error) {
	p, err := rt.Route(rt.Request{Op: op}, rt.Facts{
		Available: []string{"local.photo", "local.xmp"}, Authorized: true, Fresh: true, BudgetOK: true,
	})
	if err != nil {
		return p, err
	}
	if p.Step != "execute" {
		return p, errors.New("operation not available here")
	}
	return p, nil
}

func verified(p rt.Plan, e Evidence, value any) (Report, error) {
	step, _, err := rt.Next(rt.Observation{Minimum: p.Check, Current: e.Level, Verdict: "pass", BudgetOK: true})
	if err != nil || step != "accept" || e.Revision == "" {
		return Report{}, errors.New("evidence check incomplete")
	}
	return Report{p, e, value}, nil
}

func (h *Host) Cull(ctx context.Context, id string, top int) (journal.Status, error) {
	if h.Root == nil || top < 1 || top > 2000 {
		return journal.Status{}, errors.New("expected configured collection and top 1..2000")
	}
	h.bg.mu.Lock()
	busy := h.bg.current != nil || h.bg.closed
	h.bg.mu.Unlock()
	if busy {
		return journal.Status{}, errors.New("decoder unavailable, poll active job")
	}
	return h.cull(ctx, id, top, func() {}, func() {})
}
func (h *Host) cull(ctx context.Context, id string, top int, claim, progress func()) (journal.Status, error) {
	plan, err := local("photo.cull")
	if err != nil {
		return journal.Status{}, err
	}
	return h.Store.Run(id, "photo.cull", []any{h.input, top}, func(j journal.Job) (any, error) {
		claim()
		m, err := h.Decoder.Cull(ctx, h.Root, top, func(name string, b []byte) error {
			if err := j.Write(name, b); err != nil {
				return err
			}
			progress()
			return nil
		})
		if err != nil {
			return nil, err
		}
		if err = j.JSON("manifest.json", m); err != nil {
			return nil, err
		}
		page, err := photo.Review(m)
		if err != nil {
			return nil, err
		}
		if err = j.Write("review.html", page); err != nil {
			return nil, err
		}
		// Re-read the manifest and every preview before committing the job.
		b, err := j.Read("manifest.json")
		if err != nil {
			return nil, err
		}
		saved, err := photo.Parse(b)
		if err != nil {
			return nil, err
		}
		if saved.Revision != m.Revision {
			return nil, errors.New("manifest mismatch")
		}
		checked := map[string]bool{}
		for _, a := range m.Assets {
			if checked[a.Thumb] {
				continue
			}
			checked[a.Thumb] = true
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			b, err := j.Read(a.Thumb)
			if err != nil {
				return nil, err
			}
			if photo.Digest(b) != a.ThumbSHA256 {
				return nil, errors.New("preview digest mismatch")
			}
		}
		pageRead, err := j.Read("review.html")
		if err != nil {
			return nil, err
		}
		if photo.Digest(pageRead) != photo.Digest(page) {
			return nil, errors.New("review write failed")
		}
		return verified(plan, Evidence{rt.Sparse, "local.photo", m.Revision, "all decoded thumbnails, no aesthetic verdict"},
			map[string]any{"photos": len(m.Assets), "groups": m.Groups, "picks": m.Picks, "skipped": len(m.Skipped),
				"review": "job-" + id + "/review.html", "manifest": "job-" + id + "/manifest.json"})
	})
}

func (h *Host) Collection(id string) (journal.Job, photo.Manifest, error) {
	j, err := h.Store.Verified(id, "photo.cull")
	if err != nil {
		return j, photo.Manifest{}, err
	}
	b, err := j.Read("manifest.json")
	if err != nil {
		return j, photo.Manifest{}, err
	}
	m, err := photo.Parse(b)
	if err != nil {
		return j, m, err
	}
	st, err := h.Store.Status(id)
	if err != nil {
		return j, m, err
	}
	var report Report
	if json.Unmarshal(st.Result, &report) != nil || report.Evidence.Revision != m.Revision {
		return j, m, errors.New("stale manifest")
	}
	// A job created under another collection root cannot be rebound to this host.
	key, _ := json.Marshal([]any{h.input, m.Requested})
	if st.Hash != photo.Digest(key) {
		return j, m, errors.New("input root mismatch")
	}
	return j, m, nil
}

func (h *Host) Choose(id, source string, s photo.Selection) (journal.Status, error) {
	plan, err := local("photo.select")
	if err != nil {
		return journal.Status{}, err
	}
	_, m, err := h.Collection(source)
	if err != nil {
		return journal.Status{}, err
	}
	chosen, err := photo.Choose(m, s)
	if err != nil {
		return journal.Status{}, err
	}
	return h.Store.Run(id, "photo.select", []any{source, s}, func(j journal.Job) (any, error) {
		for _, a := range chosen {
			if err := photo.Check(h.Root, a); err != nil {
				return nil, err
			}
		}
		if len(s.Marks) > 0 || len(s.Stars) > 0 {
			if err := j.JSON("feedback.json", s); err != nil {
				return nil, err
			}
		}
		if err := j.JSON("selected.json", chosen); err != nil {
			return nil, err
		}
		b, err := j.Read("selected.json")
		if err != nil {
			return nil, err
		}
		expected, _ := json.MarshalIndent(chosen, "", "  ")
		if string(b) != string(expected)+"\n" {
			return nil, errors.New("selection mismatch")
		}
		return verified(plan, Evidence{rt.State, "local.photo", m.Revision, "SHA-256 of all selected files"},
			map[string]any{"count": len(chosen), "selection": "job-" + id + "/selected.json", "sha256": photo.Digest(b)})
	})
}

func (h *Host) Sheet(id string, ids []string) (Report, []byte, error) {
	plan, err := local("photo.review")
	if err != nil {
		return Report{}, nil, err
	}
	j, m, err := h.Collection(id)
	if err != nil {
		return Report{}, nil, err
	}
	var items []photo.Asset
	for _, id := range ids {
		a, err := m.Find(id)
		if err != nil {
			return Report{}, nil, err
		}
		items = append(items, a)
	}
	r, err := os.OpenRoot(j.Dir)
	if err != nil {
		return Report{}, nil, err
	}
	defer r.Close()
	b, err := photo.Sheet(r, items)
	if err != nil {
		return Report{}, nil, err
	}
	report, err := verified(plan, Evidence{rt.Sparse, "saved previews", m.Revision, "row major, up to four columns"}, ids)
	return report, b, err
}

func (h *Host) Region(id, asset string, x, y, w, ht int) (Report, []byte, error) {
	return h.region(context.Background(), id, asset, x, y, w, ht, false)
}
func (h *Host) region(ctx context.Context, id, asset string, x, y, w, ht int, develop bool) (Report, []byte, error) {
	plan, err := local("photo.region")
	if err != nil {
		return Report{}, nil, err
	}
	_, m, err := h.Collection(id)
	if err != nil {
		return Report{}, nil, err
	}
	a, err := m.Find(asset)
	if err != nil {
		return Report{}, nil, err
	}
	b, err := h.Decoder.Region(ctx, h.Root, a, x, y, w, ht, develop)
	if err != nil {
		return Report{}, nil, err
	}
	kind := a.Source
	if develop {
		kind = "libraw"
	}
	report, err := verified(plan, Evidence{rt.Dense, kind, a.SHA256, fmt.Sprintf("oriented pixels x=%d y=%d w=%d h=%d, JPEG preview", x, y, w, ht)}, a.ID)
	return report, b, err
}

func (h *Host) Recipe(id string, r photo.Recipe) (journal.Status, error) {
	plan, err := local("raw.recipe")
	if err != nil {
		return journal.Status{}, err
	}
	b, err := r.XMP()
	if err != nil {
		return journal.Status{}, err
	}
	return h.Store.Run(id, "raw.recipe", r, func(j journal.Job) (any, error) {
		if err := j.Write("settings.xmp", b); err != nil {
			return nil, err
		}
		saved, err := j.Read("settings.xmp")
		if err != nil {
			return nil, err
		}
		if photo.Digest(saved) != photo.Digest(b) {
			return nil, errors.New("XMP mismatch")
		}
		return verified(plan, Evidence{rt.State, "local.xmp", photo.Digest(b), "XML and bytes only, not applied to a RAW file"},
			map[string]any{"artifact": "job-" + id + "/settings.xmp"})
	})
}
