package runtime

import (
	"encoding/json"
	"testing"
)

func FuzzDecide(f *testing.F) {
	f.Add([]byte(`{"request":{"op":"publish.commit","phase":"unknown"},"facts":{"available":["api.publisher"]}}`))
	f.Add([]byte(`{"observation":{"minimum":3,"current":2,"verdict":"insufficient","budget_ok":true}}`))
	f.Fuzz(func(t *testing.T, b []byte) {
		v, err := DecideJSON(b)
		if err != nil {
			return
		}
		if _, err := json.Marshal(v); err != nil {
			t.Fatal(err)
		}
		if p, ok := v.(Plan); ok {
			if p.Observe < State || p.Observe > Live || p.Check < State || p.Check > Dense {
				t.Fatal(p)
			}
			if p.Step == "execute" && (p.Provider == "" || p.Provider == "ui.stream") {
				t.Fatal(p)
			}
			if p.Step == "ui_step" && p.Observe != Live {
				t.Fatal(p)
			}
		}
	})
}

func TestInvalidDecisions(t *testing.T) {
	for _, s := range []string{
		`{}`, `{"facts":{}}`, `{"facts":{},"request":{"op":"evil"}}`,
		`{"request":{"op":"photo.cull","need":5},"facts":{}}`,
		`{"request":{"op":"photo.cull","phase":"unsupported_no_effect"},"facts":{}}`,
		`{"request":{"op":"photo.cull","phase":"whatever"},"facts":{}}`,
		`{"observation":{"current":5,"minimum":4,"verdict":"pass"}}`,
		`{"request":{"op":"video.fade"},"facts":{},"observation":{}}`,
	} {
		if _, e := DecideJSON([]byte(s)); e == nil {
			t.Fatal("accepted", s)
		}
	}
}
