package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"

	"creative-runtime/internal/agent"
	"creative-runtime/internal/fixtures"
	"creative-runtime/internal/journal"
	"creative-runtime/photo"
	rt "creative-runtime/runtime"
)

const help = `Creative Runtime 0.2 · local creative workflow tools
  creative demo   --out NEW_DIR
  creative studio --input DIR --work DIR --id CULL_ID [--raw-decoder PATH] [--export NEW_DIR]
  creative cull   --input DIR --work DIR --id ID --top 30
  creative select --input DIR --work DIR --id ID --source CULL_ID --file selection.json
  creative serve  --work DIR [--input DIR] [--ps-dir DIR] [--video FILE --ffmpeg EXE]
                  [--resolve [--resolve-frames] [--resolve-edit TIMELINE_ID] -- MCP_COMMAND [ARGS...]]
  creative frames --video FILE --start 0 --end 12 --stride 1 --out NEW_JPEG
  creative status --work DIR --id ID
  creative decide < request.json                         simulation only
  creative resolve --mode discover|inspect|frame [flags] -- MCP_COMMAND [ARGS...]
  creative catalog                                       potential operations
  creative version
`

func printJSON(v any) error {
	e := json.NewEncoder(os.Stdout)
	e.SetIndent("", "  ")
	return e.Encode(v)
}
func status(s journal.Status, err error) error {
	if err != nil {
		return err
	}
	if err = printJSON(s); err != nil {
		return err
	}
	if s.State != "verified" {
		return fmt.Errorf("job %s: %s %s", s.ID, s.State, s.Message)
	}
	return nil
}
func run(ctx context.Context, args []string) error {
	if len(args) == 0 {
		fmt.Print(help)
		return nil
	}
	cmd := args[0]
	switch cmd {
	case "help", "--help", "-h":
		fmt.Print(help)
		return nil
	case "version", "--version":
		fmt.Println(agent.Version)
		return nil
	case "frames":
		return frames(ctx, args[1:])
	case "resolve":
		return resolve(ctx, args[1:])
	case "catalog":
		return printJSON(rt.Catalog())
	case "decide":
		b, err := io.ReadAll(io.LimitReader(os.Stdin, 65537))
		if err != nil {
			return err
		}
		v, err := rt.DecideJSON(b)
		if err != nil {
			return err
		}
		return printJSON(v)
	case "studio", "demo", "cull", "select", "serve", "status":
	default:
		return fmt.Errorf("unknown command %q", cmd)
	}
	f := flag.NewFlagSet(cmd, flag.ContinueOnError)
	input, work, id, output, source, file := "", "", "", "", "", ""
	rawDecoder := ""
	if cmd == "serve" || cmd == "cull" || cmd == "studio" {
		f.StringVar(&rawDecoder, "raw-decoder", "", "optional path to dcraw_emu")
	}
	if cmd == "studio" {
		f.StringVar(&output, "export", "", "create offline desk with full JPEGs instead of loopback server")
	}
	editTimeline := ""
	useResolve, resolveFrames := false, false
	psDir, movie, ff := "", "", ""
	if cmd == "serve" {
		f.StringVar(&editTimeline, "resolve-edit", "", "authorize fade-in writes only on this current timeline ID")
		f.BoolVar(&useResolve, "resolve", false, "enable configured Resolve MCP command after --")
		f.BoolVar(&resolveFrames, "resolve-frames", false, "allow playhead-moving capture")
		f.StringVar(&movie, "video", "", "optional video for video_sample")
		f.StringVar(&ff, "ffmpeg", "ffmpeg", "FFmpeg executable")
		f.StringVar(&psDir, "ps-dir", "", "optional private Photoshop exchange directory")
	}
	top := 30
	if cmd == "demo" {
		f.StringVar(&output, "out", "", "new demo directory")
	} else {
		if cmd != "status" {
			f.StringVar(&input, "input", "", "read-only photo directory")
		}
		f.StringVar(&work, "work", "", "private working directory")
		if cmd != "serve" {
			f.StringVar(&id, "id", "", "job identifier")
		}
		if cmd == "cull" {
			f.IntVar(&top, "top", 30, "maximum picks")
		}
		if cmd == "select" {
			f.StringVar(&source, "source", "", "cull job identifier")
			f.StringVar(&file, "file", "", "selection JSON")
		}
	}
	if err := f.Parse(args[1:]); err != nil {
		return err
	}
	if useResolve && f.NArg() == 0 || (resolveFrames || editTimeline != "") && !useResolve {
		return errors.New("missing --resolve and trailing MCP command")
	}
	if !useResolve && f.NArg() > 0 {
		return errors.New("unexpected arguments")
	}
	if cmd == "status" {
		if work == "" {
			return errors.New("work required")
		}
		return status(journal.Store{Dir: work}.Status(id))
	}
	if cmd == "demo" {
		if output == "" {
			return errors.New("out required")
		}
		if err := os.Mkdir(output, 0700); err != nil {
			return err
		}
		input = filepath.Join(output, "scenes")
		work = filepath.Join(output, "work")
		if err := fixtures.Demo(input); err != nil {
			return err
		}
		id = "demo"
		top = 6
	}
	var h *agent.Host
	var err error
	if cmd == "serve" && input == "" {
		h, err = agent.OpenStandalone(work)
	} else {
		h, err = agent.Open(input, work)
	}
	if err != nil {
		return err
	}
	defer h.Close()
	if rawDecoder != "" {
		h.Decoder, err = photo.NewDecoder(rawDecoder)
		if err != nil {
			return err
		}
	}
	switch cmd {
	case "studio":
		if output != "" {
			return h.ExportDesk(ctx, id, output)
		}
		return studio(ctx, h, id)
	case "serve":
		if psDir != "" {
			if err := h.EnablePhotoshop(psDir); err != nil {
				return err
			}
		}
		if movie != "" {
			if err := h.EnableVideo(movie, ff); err != nil {
				return err
			}
		}
		if useResolve {
			if err := h.EnableResolve(ctx, f.Args(), resolveFrames); err != nil {
				return err
			}
		}
		if editTimeline != "" {
			if err := h.AllowFadeEdits(editTimeline); err != nil {
				return err
			}
		}
		stop := context.AfterFunc(ctx, func() { _ = os.Stdin.Close() })
		defer stop()
		return h.Serve(ctx, os.Stdin, os.Stdout)
	case "select":
		b, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		var selection photo.Selection
		if err = json.Unmarshal(b, &selection); err != nil {
			return err
		}
		return status(h.Choose(id, source, selection))
	default:
		if err := status(h.Cull(ctx, id, top)); err != nil {
			return err
		}
		fmt.Fprintln(os.Stderr, "Review:", filepath.Join(h.Store.Dir, "job-"+id, "review.html"))
		return nil
	}
}
func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	if err := run(ctx, os.Args[1:]); err != nil && !errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(os.Stderr, "creative:", err)
		os.Exit(1)
	}
}
