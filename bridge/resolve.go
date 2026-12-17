// Package bridge contains the host-specific adapters. Resolve uses MCP stdio.
// The executable and arguments are always configured by the operator.
package bridge

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"time"

	"creative-runtime/photo"
	rt "creative-runtime/runtime"
)

type object = map[string]any

type Client struct {
	in    io.WriteCloser
	out   *bufio.Scanner
	cmd   *exec.Cmd
	seq   int
	tools []string
}
type Discovery struct {
	Protocol     string `json:"protocol"`
	Count        int    `json:"tools_count"`
	Inspect      bool   `json:"has_timeline_tool"`
	Frame        bool   `json:"has_timeline_frame_tool"`
	LiveVerified bool   `json:"live_verified"`
}

func Connect(ctx context.Context, command []string) (*Client, Discovery, error) {
	if len(command) < 1 || command[0] == "" {
		return nil, Discovery{}, errors.New("provide operator-configured MCP server command after --")
	}
	cmd := exec.CommandContext(ctx, command[0], command[1:]...)
	cmd.Env = append(os.Environ(), "DAVINCI_RESOLVE_MCP_UPDATE_CHECK=0", "PYTHONDONTWRITEBYTECODE=1")
	cmd.Stderr = os.Stderr
	cmd.WaitDelay = 2 * time.Second
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, Discovery{}, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		in.Close()
		return nil, Discovery{}, err
	}
	if err = cmd.Start(); err != nil {
		in.Close()
		out.Close()
		return nil, Discovery{}, err
	}
	c := &Client{in: in, out: bufio.NewScanner(out), cmd: cmd}
	c.out.Buffer(make([]byte, 64<<10), 32<<20)
	d, err := c.discover()
	if err != nil {
		c.Close()
		return nil, d, err
	}
	return c, d, nil
}

func (c *Client) Close() {
	c.in.Close()
	timer := time.AfterFunc(2*time.Second, func() { _ = c.cmd.Process.Kill() })
	defer timer.Stop()
	_ = c.cmd.Wait()
}

func (c *Client) send(v any) error { return json.NewEncoder(c.in).Encode(v) }
func (c *Client) call(method string, params object, target any) error {
	c.seq++
	if err := c.send(object{"jsonrpc": "2.0", "id": c.seq, "method": method, "params": params}); err != nil {
		return err
	}
	for c.out.Scan() {
		var msg struct {
			ID     json.RawMessage `json:"id"`
			Result json.RawMessage `json:"result"`
			Method string          `json:"method"`
			Error  *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.Unmarshal(c.out.Bytes(), &msg); err != nil {
			return fmt.Errorf("MCP framing: %w", err)
		}
		if len(msg.ID) == 0 {
			continue
		}
		if msg.Method != "" {
			reply := object{"jsonrpc": "2.0", "id": msg.ID}
			if msg.Method == "ping" {
				reply["result"] = object{}
			} else {
				reply["error"] = object{"code": -32601, "message": "not supported"}
			}
			if err := c.send(reply); err != nil {
				return err
			}
			continue
		}
		if string(msg.ID) != fmt.Sprint(c.seq) {
			return errors.New("MCP response ID mismatch")
		}
		if msg.Error != nil {
			return errors.New(msg.Error.Message)
		}
		return json.Unmarshal(msg.Result, target)
	}
	if err := c.out.Err(); err != nil {
		return err
	}
	return errors.New("MCP transport closed, result unknown")
}
func (c *Client) discover() (Discovery, error) {
	const version = "2025-06-18"
	var r struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	if err := c.call("initialize", object{"protocolVersion": version, "capabilities": object{}, "clientInfo": object{"name": "creative-runtime", "version": "0.2.0"}}, &r); err != nil {
		return Discovery{}, err
	}
	if r.ProtocolVersion != version {
		return Discovery{}, fmt.Errorf("incompatible MCP version %q", r.ProtocolVersion)
	}
	if err := c.send(object{"jsonrpc": "2.0", "method": "notifications/initialized"}); err != nil {
		return Discovery{}, err
	}
	params := object{}
	for i := 0; i < 16; i++ {
		var list struct {
			Tools []struct {
				Name string `json:"name"`
			} `json:"tools"`
			Next string `json:"nextCursor"`
		}
		if err := c.call("tools/list", params, &list); err != nil {
			return Discovery{}, err
		}
		for _, t := range list.Tools {
			c.tools = append(c.tools, t.Name)
		}
		if list.Next == "" {
			return Discovery{version, len(c.tools), slices.Contains(c.tools, "timeline"), slices.Contains(c.tools, "timeline_frame"), false}, nil
		}
		params["cursor"] = list.Next
	}
	return Discovery{}, errors.New("too many pages")
}

type block struct {
	Type string `json:"type"`
	Text string `json:"text"`
	Data []byte `json:"data"`
	MIME string `json:"mimeType"`
}
type toolResult struct {
	IsError    bool            `json:"isError"`
	Content    []block         `json:"content"`
	Structured json.RawMessage `json:"structuredContent"`
}

func (c *Client) tool(name, action string, params object) (toolResult, error) {
	var result toolResult
	if !slices.Contains(c.tools, name) {
		return result, fmt.Errorf("missing MCP tool %q", name)
	}
	err := c.call("tools/call", object{"name": name, "arguments": object{"action": action, "params": params}}, &result)
	if err != nil {
		return result, err
	}
	if result.IsError {
		for _, v := range result.Content {
			if v.Text != "" {
				return result, fmt.Errorf("MCP error: %.500s", v.Text)
			}
		}
		return result, errors.New("MCP error")
	}
	return result, nil
}

type Timeline struct {
	Name     string `json:"name"`
	ID       string `json:"id"`
	Start    int    `json:"start_frame"`
	End      int    `json:"end_frame"`
	Timecode string `json:"start_timecode"`
}

func (c *Client) Inspect() (Timeline, error) {
	resp, err := c.tool("timeline", "get_current", object{})
	if err != nil {
		return Timeline{}, err
	}
	payload := resp.Structured
	if len(payload) == 0 {
		for _, v := range resp.Content {
			if v.Type == "text" {
				payload = []byte(v.Text)
				break
			}
		}
	}
	var tl Timeline
	if !json.Valid(payload) {
		return tl, errors.New("invalid timeline response")
	}
	var fields map[string]json.RawMessage
	if err = json.Unmarshal(payload, &fields); err != nil {
		return tl, err
	}
	if len(fields["error"]) > 0 && !bytes.Equal(fields["error"], []byte("null")) {
		return tl, fmt.Errorf("timeline error: %.500s", fields["error"])
	}
	if fields["start_frame"] == nil || fields["end_frame"] == nil || json.Unmarshal(payload, &tl) != nil || tl.ID == "" || tl.End < tl.Start {
		return Timeline{}, errors.New("expected plain timeline fields, check current timeline and envelope settings")
	}
	return tl, nil
}

func (c *Client) Capture(target string, frame int) (Timeline, []byte, error) {
	tl, err := c.Inspect()
	if err != nil {
		return Timeline{}, nil, err
	}
	if target == "" || tl.ID != target || frame < tl.Start || frame >= tl.End {
		return tl, nil, errors.New("wrong timeline or frame outside [start,end)")
	}
	res, err := c.tool("timeline_frame", "capture", object{"frame": frame, "quality": "frame", "format": "jpg", "during_playback": "refuse"})
	if err != nil {
		return tl, nil, err
	}
	if len(res.Content) != 1 || res.Content[0].Type != "image" || res.Content[0].MIME != "image/jpeg" {
		for _, b := range res.Content {
			if b.Text != "" {
				return tl, nil, fmt.Errorf("capture warning/error, inspect session before continuing: %.500s", b.Text)
			}
		}
		return tl, nil, errors.New("expected one JPEG without warnings")
	}
	now, err := c.Inspect()
	if err != nil {
		return tl, nil, err
	}
	if now != tl {
		return tl, nil, errors.New("timeline changed during capture")
	}
	data := res.Content[0].Data
	if !bytes.HasPrefix(data, []byte{255, 216}) {
		return tl, nil, errors.New("invalid JPEG")
	}
	if _, err := photo.Decode(data); err != nil {
		return tl, nil, err
	}
	return tl, data, nil
}

func (d Discovery) Plan(capture bool) (rt.Plan, error) {
	op := "video.inspect"
	if capture {
		op = "video.frame"
	}
	f := rt.Facts{Authorized: true, Fresh: true, BudgetOK: true}
	if d.Inspect && (!capture || d.Frame) {
		f.Available = []string{"mcp.resolve"}
	}
	p, e := rt.Route(rt.Request{Op: op}, f)
	if e == nil && p.Step != "execute" {
		return p, errors.New(p.Reason)
	}
	return p, e
}
