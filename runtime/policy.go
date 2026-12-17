// Package runtime contains host-independent routing decisions.
// Hosts, not agents, supply capability and authorization facts.
package runtime

import (
	"errors"
	"fmt"
)

type Level int

const (
	State Level = iota + 1
	Still
	Sparse
	Dense
	Live
)

type Operation struct {
	Name        string   `json:"name"`
	Providers   []string `json:"providers"`
	Minimum     Level    `json:"minimum"`
	Model       string   `json:"model"`
	Effect      string   `json:"effect"`
	Interactive bool     `json:"interactive"`
}

// The catalog describes potential integrations. It does not advertise availability.
var catalog = []Operation{
	{"photo.cull", []string{"local.photo"}, Sparse, "local.metrics", "artifact", false},
	{"photo.preview", []string{"local.photo"}, Still, "agent.vision", "read", false},
	{"photo.region", []string{"local.photo"}, Dense, "local.pixels", "read", false},
	{"photo.review", []string{"local.photo"}, Sparse, "agent.vision", "read", false},
	{"photo.select", []string{"local.photo"}, State, "local.rules", "artifact", false},
	{"raw.recipe", []string{"local.xmp"}, State, "local.rules", "artifact", false},
	{"raw.develop", []string{"mcp.lightroom", "native.acr"}, Still, "agent.vision", "edit", true},
	{"ps.inspect", []string{"mcp.photoshop", "uxp.file"}, State, "local.rules", "read", true},
	{"ps.duplicate", []string{"mcp.photoshop", "uxp.file"}, State, "local.rules", "edit", true},
	{"ps.preview", []string{"mcp.photoshop", "uxp.file"}, Still, "agent.vision", "read", true},
	{"ps.sharpen_copy", []string{"mcp.photoshop", "uxp.file"}, State, "local.rules", "edit", true},
	{"ps.retouch", []string{"mcp.photoshop"}, Dense, "agent.vision", "edit", true},
	{"video.inspect", []string{"mcp.resolve"}, State, "local.rules", "read", true},
	{"video.frame", []string{"mcp.resolve", "local.frames"}, Still, "agent.vision", "session", true},
	{"video.review", []string{"local.frames", "mcp.resolve"}, Sparse, "agent.vision", "read", false},
	{"video.motion", []string{"local.frames"}, Dense, "agent.vision", "read", false},
	{"video.fade_parameters", []string{"mcp.resolve"}, State, "local.rules", "edit", false},
	{"video.fade", []string{"mcp.resolve"}, Dense, "agent.vision", "edit", true},
	{"video.render", []string{"mcp.resolve"}, State, "local.rules", "artifact", true},
	{"publish.prepare", []string{"local.draft"}, Still, "local.rules", "artifact", false},
	{"publish.draft", []string{"mcp.publisher", "api.publisher"}, State, "local.rules", "upload", true},
	{"publish.commit", []string{"mcp.publisher", "api.publisher"}, State, "local.rules", "commit", true},
}

func Catalog() []Operation {
	result := append([]Operation(nil), catalog...)
	for i := range result {
		result[i].Providers = append([]string(nil), result[i].Providers...)
	}
	return result
}

type Request struct {
	Op             string `json:"op"`
	Need           Level  `json:"need,omitempty"` // optional stronger check, never a weaker one
	Phase          string `json:"phase,omitempty"`
	FailedProvider string `json:"failed_provider,omitempty"`
}

type Facts struct {
	// Capabilities must be scoped to the current operation, target and parameters.
	Available    []string `json:"available"`
	Authorized   bool     `json:"authorized"`
	Fresh        bool     `json:"fresh"`
	BudgetOK     bool     `json:"budget_ok"`
	GrantMatched bool     `json:"grant_matched,omitempty"`
	UIAllowed    bool     `json:"ui_allowed,omitempty"`
	StreamReady  bool     `json:"stream_ready,omitempty"`
	Aligned      bool     `json:"aligned,omitempty"`
}

type Plan struct {
	Step     string `json:"step"`
	Provider string `json:"provider,omitempty"`
	Observe  Level  `json:"observe"`
	Check    Level  `json:"check"`
	Model    string `json:"model"`
	Effect   string `json:"effect"`
	Reason   string `json:"reason"`
}

func Route(r Request, f Facts) (Plan, error) {
	var op Operation
	for _, e := range catalog {
		if e.Name == r.Op {
			op = e
			break
		}
	}
	if op.Name == "" {
		return Plan{}, fmt.Errorf("unknown operation %q", r.Op)
	}
	if r.Need < 0 || r.Need > Dense {
		return Plan{}, errors.New("need must be 0..4, live is a control mode")
	}
	p := Plan{Observe: State, Check: max(r.Need, op.Minimum), Model: op.Model, Effect: op.Effect}
	finish := func(step, reason string) (Plan, error) { p.Step = step; p.Reason = reason; return p, nil }
	switch r.Phase {
	case "verified":
		return finish("done", "all checks passed")
	case "in_flight", "unknown":
		return finish("reconcile", "effect uncertain, no retry")
	case "ack":
		if !f.Authorized {
			return finish("wait", "observation requires access")
		}
		if !f.BudgetOK {
			return finish("pause", "observation budget exhausted")
		}
		if !f.Fresh {
			return finish("refresh", "capture post-action revision")
		}
		p.Observe = p.Check
		return finish("verify", "check evidence at required coverage")
	case "failed":
		return finish("replan", "known failure")
	case "unsupported_no_effect":
		valid := false
		for _, provider := range op.Providers {
			if r.FailedProvider == provider {
				valid = true
			}
		}
		if !valid {
			return Plan{}, errors.New("unsupported requires a matching failed_provider")
		}
	case "", "new":
		if r.FailedProvider != "" {
			return Plan{}, errors.New("failed_provider only for unsupported_no_effect")
		}
	default:
		return Plan{}, errors.New("invalid phase")
	}
	if !f.Authorized || ((op.Effect == "commit" || op.Effect == "upload") && !f.GrantMatched) {
		return finish("wait", "missing access or bound publication grant")
	}
	if !f.Fresh {
		return finish("refresh", "stale target")
	}
	if !f.BudgetOK {
		return finish("pause", "budget exhausted")
	}
	for _, provider := range op.Providers {
		if provider == r.FailedProvider {
			continue
		}
		for _, a := range f.Available {
			if a == provider {
				p.Provider = a
				return finish("execute", "supported structured action")
			}
		}
	}
	if !op.Interactive || !f.UIAllowed || !f.StreamReady {
		return finish("handoff", "no eligible executor")
	}
	p.Observe = Live
	p.Provider = "ui.stream"
	if !f.Aligned {
		return finish("align", "acquire target-bound lease")
	}
	return finish("ui_step", "single input then require new frame")
}

type Observation struct {
	Minimum    Level  `json:"minimum"`
	Current    Level  `json:"current"`
	Verdict    string `json:"verdict"`
	CanImprove bool   `json:"can_improve"`
	BudgetOK   bool   `json:"budget_ok"`
}

func Next(o Observation) (string, Level, error) {
	if o.Current < State || o.Current > Dense || o.Minimum < State || o.Minimum > Dense {
		return "", 0, errors.New("content levels 1..4 only")
	}
	switch o.Verdict {
	case "pass":
		if o.Current >= o.Minimum {
			return "accept", State, nil
		}
	case "fail":
		return "replan", State, nil
	case "stale":
		if !o.BudgetOK {
			return "pause", State, nil
		}
		return "refresh", o.Current, nil
	case "insufficient":
	default:
		return "", 0, errors.New("unknown verdict")
	}
	if !o.BudgetOK {
		return "pause", State, nil
	}
	if o.Current < o.Minimum {
		return "observe", o.Minimum, nil
	}
	if o.CanImprove && o.Current < Dense {
		return "observe", o.Current + 1, nil
	}
	return "review", State, nil
}
