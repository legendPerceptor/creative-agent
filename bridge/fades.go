package bridge

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"

	"creative-runtime/photo"
)

type Item struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Kind     string  `json:"kind"`
	Start    float64 `json:"start"`
	End      float64 `json:"end"`
	Duration float64 `json:"duration"`
}
type FadeState struct {
	Timeline string `json:"timeline"`
	Track    int    `json:"track"`
	Clip     Item   `json:"clip"`
	In       int    `json:"fade_in"`
	Out      int    `json:"fade_out"`
	Revision string `json:"revision"`
}

func (c *Client) HasItemTool() bool { return slices.Contains(c.tools, "timeline_item") }
func (r toolResult) plain(dst any) error {
	b := r.Structured
	if len(b) == 0 {
		for _, v := range r.Content {
			if v.Type == "text" {
				b = []byte(v.Text)
				break
			}
		}
	}
	var fields map[string]json.RawMessage
	if len(b) == 0 || json.Unmarshal(b, &fields) != nil {
		return errors.New("expected plain object response")
	}
	if msg := fields["error"]; len(msg) > 0 && string(msg) != "null" {
		return fmt.Errorf("Resolve: %.500s", msg)
	}
	return json.Unmarshal(b, dst)
}

func (c *Client) Items(timeline string, track int) ([]Item, error) {
	if timeline == "" || track < 1 || track > 1024 {
		return nil, errors.New("invalid timeline or video track")
	}
	tl, err := c.Inspect()
	if err != nil {
		return nil, err
	}
	if tl.ID != timeline {
		return nil, errors.New("timeline no longer current")
	}
	r, err := c.tool("timeline", "get_items", object{"timeline_id": timeline, "track_type": "video", "index": track})
	if err != nil {
		return nil, err
	}
	var list struct {
		Items []Item `json:"items"`
	}
	if err = r.plain(&list); err != nil {
		return nil, err
	}
	if list.Items == nil {
		return nil, errors.New("missing items array")
	}
	return list.Items, nil
}

func (c *Client) Fades(timeline string, track int, item string) (FadeState, error) {
	var state FadeState
	if item == "" {
		return state, errors.New("missing clip ID")
	}
	items, err := c.Items(timeline, track)
	if err != nil {
		return state, err
	}
	found := 0
	for _, it := range items {
		if it.ID == item {
			found++
			state.Clip = it
		}
	}
	if found != 1 || state.Clip.Kind != "clip" || state.Clip.Duration <= 0 {
		return state, errors.New("expected exactly one video clip")
	}
	r, err := c.tool("timeline_item", "get_fades", object{"timeline_id": timeline, "timeline_item_id": item})
	if err != nil {
		return state, err
	}
	var resp struct {
		Fades struct {
			In  *float64 `json:"FadeIn"`
			Out *float64 `json:"FadeOut"`
		} `json:"fades"`
	}
	if err = r.plain(&resp); err != nil {
		return state, err
	}
	for _, v := range []*float64{resp.Fades.In, resp.Fades.Out} {
		if v == nil || *v < 0 || *v > 1e8 || math.Trunc(*v) != *v {
			return state, errors.New("unsupported fade values")
		}
	}
	state.Timeline = timeline
	state.Track = track
	state.In = int(*resp.Fades.In)
	state.Out = int(*resp.Fades.Out)
	b, err := json.Marshal(state)
	if err != nil {
		return state, err
	}
	state.Revision = photo.Digest(b)
	return state, nil
}

var ErrWriteUnknown = errors.New("Resolve write outcome unknown, reconcile with resolve_fades")

// FadeIn preserves FadeOut and never dispatches on a stale snapshot. This is
// optimistic concurrency, not an atomic compare-and-swap within Resolve.
func (c *Client) FadeIn(timeline string, track int, item, revision string, frames int) (FadeState, FadeState, error) {
	before, err := c.Fades(timeline, track, item)
	if err != nil {
		return before, FadeState{}, err
	}
	if before.Revision != revision {
		return before, FadeState{}, errors.New("stale fade snapshot")
	}
	if frames < 0 || frames > 10000 || float64(frames+before.Out) > before.Clip.Duration {
		return before, FadeState{}, errors.New("fade exceeds clip or frame bound")
	}
	if frames == before.In {
		return before, before, nil
	}
	r, err := c.tool("timeline_item", "set_fades", object{
		"timeline_id": timeline, "timeline_item_id": item,
		"options": object{"FadeIn": frames, "FadeOut": before.Out},
	})
	if err != nil {
		return before, FadeState{}, errors.Join(ErrWriteUnknown, err)
	}
	var ack struct {
		Success bool `json:"success"`
	}
	if err = r.plain(&ack); err != nil || !ack.Success {
		return before, FadeState{}, errors.Join(ErrWriteUnknown, err)
	}
	after, err := c.Fades(timeline, track, item)
	if err != nil || after.Clip != before.Clip || after.In != frames || after.Out != before.Out {
		return before, after, errors.Join(ErrWriteUnknown, err)
	}
	return before, after, nil
}
