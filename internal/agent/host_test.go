package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"creative-runtime/internal/fixtures"
	"creative-runtime/photo"
)

func setup(t *testing.T) *Host {
	t.Helper()
	d := t.TempDir()
	input := filepath.Join(d, "输入")
	if err := os.Mkdir(input, 0700); err != nil {
		t.Fatal(err)
	}
	b, err := photo.JPEG(fixtures.Scene(1, 0, 160, 120), 90)
	if err != nil {
		t.Fatal(err)
	}
	c, err := photo.JPEG(fixtures.Scene(4, 0, 160, 120), 90)
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{"甲.jpg": b, "乙.JPEG": b, "丙.jpg": c, "损坏.jpg": {}, "file.NEF": {1}} {
		if err := os.WriteFile(filepath.Join(input, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	h, err := Open(input, filepath.Join(d, "输出"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { h.Close() })
	return h
}

func TestWorkflow(t *testing.T) {
	h := setup(t)
	ctx := context.Background()
	st, err := h.Cull(ctx, "roll", 3)
	if err != nil || st.State != "verified" {
		t.Fatal(st, err)
	}
	j, m, err := h.Collection("roll")
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Assets) != 3 || m.Picks != 2 || m.Groups != 2 || len(m.Skipped) != 2 {
		t.Fatal(m)
	}
	if _, err = j.Read("review.html"); err != nil {
		t.Fatal(err)
	}
	a := m.Assets[0]
	report, b, err := h.Sheet("roll", []string{a.ID, m.Assets[1].ID})
	if err != nil || report.Evidence.Level != 3 {
		t.Fatal(err)
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil || cfg.Width != 720 {
		t.Fatal(cfg, err)
	}
	_, b, err = h.Region("roll", a.ID, 5, 6, 20, 12)
	if err != nil {
		t.Fatal(err)
	}
	cfg, _, err = image.DecodeConfig(bytes.NewReader(b))
	if err != nil || cfg.Width != 20 || cfg.Height != 12 {
		t.Fatal(cfg, err)
	}
	if _, _, err = h.Region("roll", a.ID, 5, 6, 200, 12); err == nil {
		t.Fatal("oversize crop")
	}
	s := photo.Selection{Revision: m.Revision, IDs: []string{a.ID}}
	st, err = h.Choose("select", "roll", s)
	if err != nil || st.State != "verified" {
		t.Fatal(st, err)
	}
	if err := os.WriteFile(filepath.Join(h.input, a.Path), []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err = h.Region("roll", a.ID, 1, 1, 10, 10); err == nil {
		t.Fatal("stale crop")
	}
	st, err = h.Choose("select2", "roll", s)
	if err != nil || st.State != "failed" {
		t.Fatal("stale pick", st, err)
	}
	s.Revision = "other"
	if _, err = h.Choose("select3", "roll", s); err == nil {
		t.Fatal("wrong revision accepted")
	}
}

func TestServer(t *testing.T) {
	h := setup(t)
	stream := `{"jsonrpc":"2.0","id":0,"method":"tools/list"}
{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}
{"jsonrpc":"2.0","method":"notifications/initialized"}
{"jsonrpc":"2.0","id":2,"method":"tools/list"}
{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"photo_cull","arguments":{"id":"roll","top":2}}}
{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"photo_list","arguments":{"source":"roll"}}}
{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"photo_sheet","arguments":{"source":"roll","ids":["P0001"]}}}
{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"photo_region","arguments":{"source":"roll","asset":"P0001","x":0,"y":1,"w":12,"h":15}}}
{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"photo_cull","arguments":{"id":"bad","top":1,"input":"/"}}}
{"jsonrpc":"2.0","id":8,"method":"tools/call","params":{"name":"raw_recipe","arguments":{"id":"look","exposure":0.4,"highlights":-20,"contrast":3,"shadows":12,"vibrance":5}}}
`
	var output bytes.Buffer
	if err := h.Serve(context.Background(), strings.NewReader(stream), &output); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(output.String()), "\n")
	if len(lines) != 9 {
		t.Fatal(len(lines))
	}
	for i, line := range lines {
		if !json.Valid([]byte(line)) || strings.Contains(line, `"error":`) != (i == 0) || strings.Contains(line, `"isError":true`) != (i == 7) {
			t.Fatal(i, line)
		}
		if (i == 5 || i == 6) && !strings.Contains(line, `"mimeType":"image/jpeg"`) {
			t.Fatal(i)
		}
	}
}

func TestBackgroundCull(t *testing.T) {
	h := setup(t)
	if _, err := h.Start(context.Background(), "../bad", 3); err == nil {
		t.Fatal("invalid ID")
	}
	if _, err := h.Start(context.Background(), "async", 3); err != nil {
		t.Fatal(err)
	}
	h.bg.mu.Lock()
	active := h.bg.current
	h.bg.mu.Unlock()
	if active != nil {
		<-active.done
	}
	if _, _, err := h.Collection("async"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Start(context.Background(), "async", 2); err == nil {
		t.Fatal("conflicting ID")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := h.Start(ctx, "cancelled", 3); err != nil {
		t.Fatal(err)
	}
	h.bg.stop()
	if st, err := h.Store.Status("cancelled"); err != nil || st.State != "cancelled" {
		t.Fatal(st, err)
	}
}
