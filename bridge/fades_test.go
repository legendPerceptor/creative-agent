package bridge

import (
	"errors"
	"strings"
	"testing"
)

func TestFadeEdit(t *testing.T) {
	read := func(in int) []any {
		return []any{
			object{"structuredContent": object{"name": "Demo", "id": "tl1", "start_frame": 0, "end_frame": 1000}},
			object{"structuredContent": object{"items": []Item{{"c", "example", "clip", 2, 52, 50}}}},
			object{"structuredContent": object{"fades": object{"FadeIn": float64(in), "FadeOut": 5.0}}},
		}
	}
	c, _ := scripted(t, read(2)...)
	c.tools = append(c.tools, "timeline_item")
	original, e := c.Fades("tl1", 1, "c")
	if e != nil {
		t.Fatal(e)
	}
	for _, tc := range []struct {
		rev      string
		in       int
		readback int
		send     bool
		ok       bool
	}{
		{"stale", 12, 12, false, false},
		{original.Revision, 48, 48, false, false},
		{original.Revision, 2, 2, false, true},
		{original.Revision, 12, 12, true, true},
		{original.Revision, 12, 9, true, false},
		{original.Revision, 12, -1, true, false},
	} {
		replies := read(2)
		if tc.readback >= 0 {
			replies = append(replies, object{"structuredContent": object{"success": true}})
			replies = append(replies, read(tc.readback)...)
		}
		c, w := scripted(t, replies...)
		c.tools = append(c.tools, "timeline_item")
		_, after, e := c.FadeIn("tl1", 1, "c", tc.rev, tc.in)
		if (e == nil) != tc.ok || strings.Contains(w.String(), "set_fades") != tc.send {
			t.Fatal(tc, e, w.String())
		}
		if tc.send && (!strings.Contains(w.String(), `"FadeOut":5`) || strings.Count(w.String(), "set_fades") != 1) {
			t.Fatal(w.String())
		}
		if tc.send && !tc.ok && !errors.Is(e, ErrWriteUnknown) {
			t.Fatal(tc, e)
		}
		if tc.ok && (after.Out != 5 || after.In != tc.in) {
			t.Fatal(tc, after)
		}
	}
}
