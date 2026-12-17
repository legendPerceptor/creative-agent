package agent

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"creative-runtime/bridge"
	"creative-runtime/internal/journal"
	rt "creative-runtime/runtime"
)

func (h *Host) EnablePhotoshop(dir string) error {
	for _, other := range []string{h.input, h.Store.Dir} {
		if other == "" {
			continue
		}
		if err := journal.Disjoint(other, dir); err != nil {
			return err
		}
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	info, err := os.Lstat(abs)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return errors.New("select a private existing folder for UXP")
	}
	h.ps = &bridge.Exchange{Dir: abs}
	return nil
}

type PSArgs struct {
	ID        string  `json:"id"`
	Session   string  `json:"session"`
	Document  int     `json:"document"`
	History   int     `json:"history"`
	Amount    int     `json:"amount"`
	Radius    float64 `json:"radius"`
	Threshold int     `json:"threshold"`
}

func (h *Host) psCall(ctx context.Context, op string, a PSArgs) (any, []byte, error) {
	if h.ps == nil {
		return nil, nil, errors.New("Photoshop not configured")
	}
	if op == "ps.inspect" {
		binding, err := h.ps.Binding()
		if err != nil {
			return nil, nil, err
		}
		a.Document = binding.Document
		a.Session = binding.Session
	}
	send := func() (Report, []byte, error) {
		binding, err := h.ps.Binding()
		if err != nil {
			return Report{}, nil, err
		}
		canRead := op == "ps.inspect" || op == "ps.preview"
		p, err := rt.Route(rt.Request{Op: op}, rt.Facts{Available: []string{"uxp.file"}, Fresh: binding.Document == a.Document && binding.Session == a.Session, Authorized: canRead || binding.AllowCopy, BudgetOK: true})
		if err != nil {
			return Report{}, nil, err
		}
		if p.Step != "execute" {
			return Report{}, nil, errors.New(p.Reason)
		}
		r, err := h.ps.Call(ctx, bridge.PSRequest{Op: op, Session: a.Session, Document: a.Document, History: a.History, Amount: a.Amount, Radius: a.Radius, Threshold: a.Threshold})
		if err != nil {
			return Report{}, nil, err
		}
		img := r.Preview
		r.Preview = nil
		doc := r.Source
		coverage := "document identity and history"
		if r.Copy != nil {
			doc = *r.Copy
			coverage = "new unsaved document and dimensions, visual quality unverified"
		}
		if len(img) > 0 {
			coverage = "composite JPEG preview"
		}
		ev := Evidence{p.Check, "uxp.file", fmt.Sprintf("%s/%d/%d", a.Session, doc.ID, doc.History), coverage}
		report, err := verified(p, ev, r)
		return report, img, err
	}
	if op == "ps.inspect" || op == "ps.preview" {
		return send()
	}
	return result(h.Store.Run(a.ID, op, a, func(j journal.Job) (any, error) {
		report, _, err := send()
		if errors.Is(err, bridge.ErrUncertain) {
			return nil, errors.Join(journal.ErrUnknown, err)
		}
		return report, err
	}))
}

func (h *Host) psTools() []Tool {
	if h.ps == nil {
		return nil
	}
	target := func() obj {
		return obj{"session": obj{"type": "string"}, "document": obj{"type": "integer", "minimum": 1}, "history": obj{"type": "integer", "minimum": 1}}
	}
	copyProps := func() obj {
		p := target()
		p["id"] = obj{"type": "string", "pattern": "^[a-z0-9][a-z0-9_-]{0,63}$"}
		return p
	}
	sharp := copyProps()
	sharp["amount"] = obj{"type": "integer", "minimum": 1, "maximum": 250}
	sharp["radius"] = obj{"type": "number", "minimum": 0.1, "maximum": 5}
	sharp["threshold"] = obj{"type": "integer", "minimum": 0, "maximum": 50}
	call := func(op string) func(context.Context, PSArgs) (any, []byte, error) {
		return func(ctx context.Context, a PSArgs) (any, []byte, error) { return h.psCall(ctx, op, a) }
	}
	return []Tool{
		bind("ps_inspect", "Inspect the single document currently bound by the Photoshop panel.", obj{}, nil, call("ps.inspect")),
		bind("ps_preview", "Read a JPEG preview of the bound document at the given history state.", target(), nil, call("ps.preview")),
		bind("ps_duplicate", "Create an unsaved copy when enabled in the panel. Do not repeat unknown results.", copyProps(), nil, call("ps.duplicate")),
		bind("ps_sharpen_copy", "Create an unsaved merged copy, sharpen a duplicate layer there. Visually review before saving.", sharp, nil, call("ps.sharpen_copy")),
	}
}
