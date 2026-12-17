package agent

import (
	"context"
	"encoding/json"
	"errors"

	"creative-runtime/internal/journal"
	"creative-runtime/publishing"
	rt "creative-runtime/runtime"
	"creative-runtime/video"
)

type DraftArgs struct {
	ID string `json:"id"`
	publishing.Metadata
}

func (h *Host) draftTools() []Tool {
	if h.video == nil {
		return nil
	}
	str := obj{"type": "string"}
	props := obj{"id": str, "platform": str, "account": str, "title": str, "body": str, "visibility": obj{"type": "string", "enum": []string{"private", "unlisted", "public"}}, "schedule": str, "cover_sha256": str}
	return []Tool{bind("publish_prepare", "Create a local draft fingerprint and first-frame preview for the bound video. Never uploads, schedules or publishes.", props, []string{"schedule", "cover_sha256"},
		func(ctx context.Context, a DraftArgs) (any, []byte, error) {
			d, err := publishing.Prepare(a.Metadata, h.video.Digest)
			if err != nil {
				return nil, nil, err
			}
			return result(h.Store.Run(a.ID, "publish.prepare", d, func(j journal.Job) (any, error) {
				p, e := rt.Route(rt.Request{Op: "publish.prepare"}, rt.Facts{Available: []string{"local.draft"}, Authorized: true, Fresh: true, BudgetOK: true})
				if e != nil || p.Step != "execute" {
					return nil, errors.New("local draft route unavailable")
				}
				_, preview, e := h.video.Sample(ctx, video.Span{Start: 0, End: 1, Stride: 1})
				if e != nil {
					return nil, e
				}
				if e = j.Write("preview.jpg", preview); e != nil {
					return nil, e
				}
				if e = j.JSON("draft.json", d); e != nil {
					return nil, e
				}
				b, e := j.Read("draft.json")
				if e != nil {
					return nil, e
				}
				var saved publishing.Draft
				if json.Unmarshal(b, &saved) != nil || saved != d {
					return nil, errors.New("draft mismatch")
				}
				return verified(p, Evidence{rt.Still, "local.draft", d.Fingerprint, "metadata and first frame only, delivery QC pending"},
					obj{"state": "local_only", "draft": "job-" + a.ID + "/draft.json", "preview": "job-" + a.ID + "/preview.jpg", "uploaded": false})
			}))
		})}
}
