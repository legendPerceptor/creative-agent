package bridge

import (
	"bufio"
	"bytes"
	"encoding/json"
	"image"
	"io"
	"strings"
	"testing"

	"creative-runtime/photo"
)

type writer struct{ io.Writer }

func (writer) Close() error { return nil }

func scripted(t *testing.T, replies ...any) (*Client, *bytes.Buffer) {
	t.Helper()
	var src, commands bytes.Buffer
	for i, r := range replies {
		if err := json.NewEncoder(&src).Encode(object{"jsonrpc": "2.0", "id": i + 1, "result": r}); err != nil {
			t.Fatal(err)
		}
	}
	return &Client{in: writer{&commands}, out: bufio.NewScanner(&src), tools: []string{"timeline", "timeline_frame"}}, &commands
}

func TestDiscover(t *testing.T) {
	c, _ := scripted(t, object{"protocolVersion": "2025-06-18"},
		object{"tools": []object{{"name": "timeline"}}, "nextCursor": "page"},
		object{"tools": []object{{"name": "timeline_frame"}}})
	c.tools = nil
	d, err := c.discover()
	if err != nil || !d.Inspect || !d.Frame || d.LiveVerified || d.Count != 2 {
		t.Fatal(d, err)
	}
}
func TestCapture(t *testing.T) {
	tl := object{"id": "tl1", "name": "demo", "start_frame": 100, "end_frame": 200, "start_timecode": "00:00:04:00"}
	read := object{"structuredContent": tl}
	img, err := photo.JPEG(image.NewRGBA(image.Rect(0, 0, 6, 6)), 90)
	if err != nil {
		t.Fatal(err)
	}
	frame := object{"type": "image", "mimeType": "image/jpeg", "data": img}
	still := object{"content": []object{frame}}
	c, w := scripted(t, read, still, read)
	a, b, err := c.Capture("tl1", 103)
	if err != nil || a.ID != "tl1" || !bytes.Equal(b, img) {
		t.Fatal(a, err)
	}
	if strings.Count(w.String(), "get_current") != 2 || !strings.Contains(w.String(), `"frame":103`) {
		t.Fatal(w.String())
	}
	for _, r := range []object{
		{"content": []object{frame, {"type": "text", "text": "restore warning"}}},
		{"isError": true}, {"content": []object{{"type": "image", "mimeType": "image/jpeg", "data": []byte("invalid")}}},
	} {
		c, _ = scripted(t, read, r, read)
		if _, _, e := c.Capture("tl1", 103); e == nil {
			t.Fatal("accepted failed capture")
		}
	}
	c, _ = scripted(t, read, still, object{"structuredContent": object{"id": "other", "start_frame": 100, "end_frame": 200}})
	if _, _, err := c.Capture("tl1", 103); err == nil {
		t.Fatal("ignored timeline change")
	}
	c, w = scripted(t, read)
	if _, _, err := c.Capture("tl1", 200); err == nil || strings.Contains(w.String(), "capture") {
		t.Fatal("bad end frame")
	}
}
