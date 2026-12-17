package publishing

import (
	"strings"
	"testing"
	"time"
)

func TestReleaseGate(t *testing.T) {
	now := time.Now()
	d, e := Prepare(Metadata{Platform: "demo", Account: "studio", Title: "Test", Visibility: "private"}, strings.Repeat("a", 64))
	if e != nil {
		t.Fatal(e)
	}
	st := State{"post-1", "draft_verified", "remote", d.MediaSHA256, true}
	g := Grant{"post-1", d.Fingerprint, "commit", now.Add(time.Minute)}
	ok, e := Next(d, st, g, now)
	if e != nil || ok.Step != "commit" || ok.IdempotencyKey == "" {
		t.Fatal(ok, e)
	}
	for _, field := range []string{"account", "visibility", "title", "media", "schedule", "body", "cover"} {
		changed := d
		switch field {
		case "account":
			changed.Account = "other"
		case "visibility":
			changed.Visibility = "public"
		case "title":
			changed.Title = "v2"
		case "media":
			changed.MediaSHA256 = strings.Repeat("e", 64)
		case "schedule":
			changed.Schedule = now.Format(time.RFC3339)
		case "body":
			changed.Body = "v2"
		case "cover":
			changed.CoverSHA256 = strings.Repeat("0", 64)
		}
		candidate, _ := Next(changed, st, g, now)
		if candidate.Step != "refresh" {
			t.Fatal(field, candidate)
		}
		changed, _ = Prepare(changed.Metadata, changed.MediaSHA256)
		candidate, _ = Next(changed, st, g, now)
		if candidate.Step == "commit" {
			t.Fatal(field, "old grant accepted")
		}
	}
	if x, _ := Next(d, st, g, g.Expires); x.Step != "wait_for_grant" {
		t.Fatal(x)
	}
	for _, phase := range []string{"unknown", "sending", "processing", "scheduled"} {
		st.Phase = phase
		if x, _ := Next(d, st, g, now); x.Step != "reconcile" {
			t.Fatal(x)
		}
	}
	st.Phase = "local"
	if x, _ := Next(d, st, g, now); x.Step != "wait_for_grant" {
		t.Fatal("wrong grant scope")
	}
}
