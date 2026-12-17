package bridge

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"creative-runtime/photo"
)

// Exchange is a private, operator-selected folder shared only with the UXP panel.
// This is a local trust boundary. It must never be shared with untrusted writers.
type Exchange struct{ Dir string }

type Document struct {
	ID      int    `json:"id"`
	History int    `json:"history"`
	Name    string `json:"name"`
	Width   int    `json:"width"`
	Height  int    `json:"height"`
	Layers  int    `json:"layers"`
}
type Binding struct {
	Session   string `json:"session"`
	Document  int    `json:"document"`
	Expires   int64  `json:"expires"`
	AllowCopy bool   `json:"allow_copy"`
}
type PSRequest struct {
	Session   string  `json:"session"`
	ID        string  `json:"id"`
	Op        string  `json:"op"`
	Document  int     `json:"document"`
	History   int     `json:"history"`
	Deadline  int64   `json:"deadline"`
	Amount    int     `json:"amount,omitempty"`
	Radius    float64 `json:"radius,omitempty"`
	Threshold int     `json:"threshold,omitempty"`
}
type PSReply struct {
	ID      string    `json:"id"`
	Session string    `json:"session"`
	State   string    `json:"state"`
	Message string    `json:"message,omitempty"`
	Source  Document  `json:"source"`
	Copy    *Document `json:"copy,omitempty"`
	Preview []byte    `json:"preview,omitempty"`
}

var ErrUncertain = errors.New("effect unknown, inspect Photoshop before continuing")
var sessionID = regexp.MustCompile("^[a-z0-9-]{8,96}$")

func readExchange(dir, name string, v any) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	info, err := root.Lstat(name)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() > 8<<20 {
		return errors.New("invalid exchange file")
	}
	f, err := root.Open(name)
	if err != nil {
		return err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 8<<20))
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}
func (x Exchange) Binding() (Binding, error) {
	var b Binding
	if err := readExchange(x.Dir, "creative-session.json", &b); err != nil {
		return b, fmt.Errorf("start the UXP panel: %w", err)
	}
	if !sessionID.MatchString(b.Session) || b.Document <= 0 || b.Expires <= time.Now().UnixMilli() {
		return b, errors.New("invalid or expired Photoshop binding")
	}
	if _, err := os.Lstat(filepath.Join(x.Dir, "creative-"+b.Session+".closed.json")); !os.IsNotExist(err) {
		return b, errors.New("Photoshop session stopped, rebind in panel")
	}
	return b, nil
}

func (x Exchange) Call(ctx context.Context, r PSRequest) (PSReply, error) {
	var reply PSReply
	binding, err := x.Binding()
	if err != nil {
		return reply, err
	}
	if binding.Document != r.Document || binding.Session != r.Session {
		return reply, errors.New("Photoshop session changed")
	}
	switch r.Op {
	case "ps.inspect":
	case "ps.preview", "ps.duplicate", "ps.sharpen_copy":
		if r.History <= 0 {
			return reply, errors.New("history required")
		}
		if r.Op != "ps.preview" && !binding.AllowCopy {
			return reply, errors.New("copy not authorized by panel")
		}
		if r.Op == "ps.sharpen_copy" && (r.Amount < 1 || r.Amount > 250 || r.Radius < .1 || r.Radius > 5 || r.Threshold < 0 || r.Threshold > 50) {
			return reply, errors.New("invalid sharpening options")
		}
	default:
		return reply, errors.New("unknown Photoshop action")
	}
	if err := ctx.Err(); err != nil {
		return reply, err
	}
	var nonce [16]byte
	if _, err = rand.Read(nonce[:]); err != nil {
		return reply, err
	}
	r.ID = hex.EncodeToString(nonce[:])
	r.Deadline = min(binding.Expires, time.Now().Add(15*time.Second).UnixMilli())
	b, err := json.Marshal(r)
	if err != nil {
		return reply, err
	}
	file, err := os.OpenFile(filepath.Join(x.Dir, "creative-"+r.ID+".request.json"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return reply, err
	}
	_, err = file.Write(b)
	if e := errors.Join(err, file.Close()); e != nil {
		return reply, fmt.Errorf("%w: %v", ErrUncertain, e)
	}
	timer := time.NewTimer(time.Until(time.UnixMilli(r.Deadline).Add(time.Second)))
	defer timer.Stop()
	tick := time.NewTicker(120 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return reply, ErrUncertain
		case <-timer.C:
			return reply, ErrUncertain
		case <-tick.C:
			var candidate PSReply
			if err := readExchange(x.Dir, "creative-"+r.ID+".reply.json", &candidate); err != nil {
				continue
			}
			if candidate.ID != r.ID || candidate.Session != r.Session {
				return reply, ErrUncertain
			}
			if candidate.State == "rejected" {
				return reply, fmt.Errorf("UXP rejected: %.300s", candidate.Message)
			}
			if candidate.State != "ok" {
				return reply, fmt.Errorf("%w: %.300s", ErrUncertain, candidate.Message)
			}
			a := candidate.Source
			if a.ID != r.Document || a.History < 1 || a.Width <= 0 || a.Height <= 0 || (r.Op != "ps.inspect" && a.History != r.History) {
				return reply, ErrUncertain
			}
			if r.Op == "ps.duplicate" || r.Op == "ps.sharpen_copy" {
				c := candidate.Copy
				if c == nil || c.ID <= 0 || c.ID == a.ID || c.Width != a.Width || c.Height != a.Height || c.History <= 0 {
					return reply, ErrUncertain
				}
			}
			if r.Op == "ps.preview" {
				if !bytes.HasPrefix(candidate.Preview, []byte{255, 216}) {
					return reply, errors.New("expected JPEG preview")
				}
				img, err := photo.Decode(candidate.Preview)
				if err != nil {
					return reply, err
				}
				if max(img.Bounds().Dx(), img.Bounds().Dy()) > 1600 {
					return reply, errors.New("preview too large")
				}
			} else {
				candidate.Preview = nil
			}
			return candidate, nil
		}
	}
}
