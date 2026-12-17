package bridge

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestExchange(t *testing.T) {
	dir := t.TempDir()
	x := Exchange{dir}
	binding := Binding{"test-session", 42, time.Now().Add(time.Minute).UnixMilli(), true}
	b, _ := json.Marshal(binding)
	if err := os.WriteFile(filepath.Join(dir, "creative-session.json"), b, 0600); err != nil {
		t.Fatal(err)
	}
	r := PSRequest{Session: binding.Session, Document: 42, History: 9, Op: "ps.duplicate"}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	ch := make(chan error, 1)
	go func() {
		for ctx.Err() == nil {
			entries, err := filepath.Glob(filepath.Join(dir, "*.request.json"))
			if err != nil {
				ch <- err
				return
			}
			if len(entries) == 1 {
				var req PSRequest
				if readExchange(dir, filepath.Base(entries[0]), &req) == nil {
					src := Document{ID: 42, History: 9, Width: 640, Height: 480}
					copy := src
					copy.ID = 43
					result := PSReply{ID: req.ID, Session: req.Session, Source: src, Copy: &copy, State: "ok"}
					data, _ := json.Marshal(result)
					ch <- os.WriteFile(filepath.Join(dir, "creative-"+req.ID+".reply.json"), data, 0600)
					return
				}
			}
			time.Sleep(5 * time.Millisecond)
		}
		ch <- ctx.Err()
	}()
	got, e := x.Call(ctx, r)
	if err := <-ch; err != nil {
		t.Fatal(err)
	}
	if e != nil || got.Copy == nil || got.Copy.ID != 43 {
		t.Fatal(got, e)
	}
	r.Document = 99
	if _, e = x.Call(ctx, r); e == nil {
		t.Fatal("wrong binding")
	}
	r.Document = 42
	short, stop := context.WithTimeout(ctx, 50*time.Millisecond)
	defer stop()
	if _, e = x.Call(short, r); !errors.Is(e, ErrUncertain) {
		t.Fatal(e)
	}
}
