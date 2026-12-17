package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"creative-runtime/internal/journal"
	"creative-runtime/photo"
)

func TestCommandWorkflow(t *testing.T) {
	d := filepath.Join(t.TempDir(), "新建 演示")
	runCmd := func(a ...string) error { return run(context.Background(), a) }
	if err := runCmd("demo", "--out", d); err != nil {
		t.Fatal(err)
	}
	if err := runCmd("demo", "--out", d); err == nil {
		t.Fatal("overwrote existing demo")
	}
	work, in := filepath.Join(d, "work"), filepath.Join(d, "scenes")
	b, err := os.ReadFile(filepath.Join(work, "job-demo", "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	m, err := photo.Parse(b)
	if err != nil || len(m.Assets) != 16 || m.Picks != 6 || m.Groups != 8 {
		t.Fatal(m.Groups, m.Picks, err)
	}
	if err = runCmd("status", "--work", work, "--id", "demo"); err != nil {
		t.Fatal(err)
	}
	pick := photo.Selection{Revision: m.Revision, IDs: []string{m.Assets[4].ID, m.Assets[0].ID}}
	file := filepath.Join(d, "selection.json")
	data, _ := json.Marshal(pick)
	if err = os.WriteFile(file, data, 0600); err != nil {
		t.Fatal(err)
	}
	if err = runCmd("select", "--work", work, "--input", in, "--source", "demo", "--id", "final", "--file", file); err != nil {
		t.Fatal(err)
	}
	if _, err = (journal.Store{Dir: work}).Verified("final", "photo.select"); err != nil {
		t.Fatal(err)
	}
	if err = runCmd("cull", "--work", in, "--input", in, "--id", "bad"); err == nil {
		t.Fatal("wrote into input")
	}
	for _, args := range [][]string{
		{"bogus"}, {"cull"}, {"select"}, {"status"}, {"demo"}, {"frames"}, {"resolve", "--mode", "unknown"},
		{"serve", "--resolve-frames", "--work", work}, {"serve", "--resolve-edit", "bad", "--work", work},
	} {
		if runCmd(args...) == nil {
			t.Fatal("accepted invalid command", args)
		}
	}
}

func TestMissingAdapters(t *testing.T) {
	if err := run(context.Background(), []string{"serve", "--work", t.TempDir(), "--resolve"}); err == nil {
		t.Fatal("missing command")
	}
}
