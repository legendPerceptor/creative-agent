package agent

import (
	"context"
	"errors"
	"time"

	"creative-runtime/bridge"
	"creative-runtime/photo"
)

// Discover the operator-supplied MCP service without making a live tool call.
// Each later tool call uses a fresh bounded session with a new capability check.
func (h *Host) EnableResolve(ctx context.Context, command []string, frames bool) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	c, d, err := bridge.Connect(ctx, command)
	if err != nil {
		return err
	}
	defer c.Close()
	if !d.Inspect || frames && !d.Frame {
		return errors.New("Resolve MCP lacks requested compound tools")
	}
	h.resolve = append([]string(nil), command...)
	h.resolveFrames = frames
	h.resolveItems = c.HasItemTool()
	return nil
}
func (h *Host) resolveTools() []Tool {
	if len(h.resolve) == 0 {
		return nil
	}
	type frameArgs struct {
		Timeline string `json:"timeline"`
		Frame    int    `json:"frame"`
	}
	call := func(capture bool) func(context.Context, frameArgs) (any, []byte, error) {
		return func(ctx context.Context, a frameArgs) (any, []byte, error) {
			ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
			defer cancel()
			c, d, err := bridge.Connect(ctx, h.resolve)
			if err != nil {
				return nil, nil, err
			}
			defer c.Close()
			p, err := d.Plan(capture)
			if err != nil {
				return nil, nil, err
			}
			if !capture {
				tl, err := c.Inspect()
				if err != nil {
					return nil, nil, err
				}
				return obj{"plan": p, "timeline": tl}, nil, nil
			}
			if a.Frame < 0 || a.Timeline == "" {
				return nil, nil, errors.New("nonnegative absolute frame and matching timeline required")
			}
			tl, b, err := c.Capture(a.Timeline, a.Frame)
			if err != nil {
				return nil, nil, err
			}
			return obj{"plan": p, "timeline": tl, "absolute_frame": a.Frame, "sha256": photo.Digest(b)}, b, nil
		}
	}
	tools := []Tool{bind("resolve_inspect", "Read current Resolve timeline identity and frame bounds. The configured server may open Resolve.", obj{}, nil, call(false))}
	if h.resolveFrames {
		tools = append(tools, bind("resolve_frame", "Capture a timeline JPEG. Temporarily moves playhead. Use the exact inspected timeline ID and absolute timeline frame.",
			obj{"timeline": obj{"type": "string"}, "frame": obj{"type": "integer", "minimum": 0}}, nil, call(true)))
	}
	return tools
}
