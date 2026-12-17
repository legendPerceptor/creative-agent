package main

import (
	"context"
	"creative-runtime/internal/agent"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestDeskHandler(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "demo")
	if e := run(context.Background(), []string{"demo", "--out", dir}); e != nil {
		t.Fatal(e)
	}
	h, e := agent.Open(filepath.Join(dir, "scenes"), filepath.Join(dir, "work"))
	if e != nil {
		t.Fatal(e)
	}
	defer h.Close()
	d, e := h.Desk("demo")
	if e != nil {
		t.Fatal(e)
	}
	handler := deskHandler(d, "127.0.0.1:8200", "/test/")
	for _, tc := range []struct {
		path string
		code int
	}{
		{"/test/", 200}, {"/test/P0001.jpg", 200}, {"/test/P0001-preview.jpg", 200}, {"/test/P0001-full.jpg", 200}, {"/test/P0001-full.jpg", 200}, {"/test/P0001-raw.jpg", 409}, {"/test/../intent.json", 404}, {"/other/", 404},
	} {
		r := httptest.NewRequest("GET", "http://127.0.0.1:8200"+tc.path, nil)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != tc.code {
			t.Fatal(tc, w.Code)
		}
	}
	r := httptest.NewRequest("GET", "http://other/test/", nil)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	if w.Code != 404 {
		t.Fatal("invalid host")
	}
	if e = os.WriteFile(filepath.Join(dir, "scenes", "Scene_01_A.jpg"), []byte("changed"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, _, e = d.Read(context.Background(), "P0001-full.jpg"); e == nil {
		t.Fatal("stale cache")
	}
}
