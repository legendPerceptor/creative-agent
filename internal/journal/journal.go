// Package journal stores immutable local jobs. A directory is the single-dispatch
// claim. Incomplete jobs are never automatically reissued after a restart.
package journal

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

type Store struct{ Dir string }
type Job struct{ Dir string }
type Intent struct {
	ID      string    `json:"id"`
	Op      string    `json:"op"`
	Hash    string    `json:"hash"`
	Started time.Time `json:"started"`
}
type Status struct {
	Intent
	State   string          `json:"state"`
	Result  json.RawMessage `json:"result,omitempty"`
	Message string          `json:"message,omitempty"`
}

var valid = regexp.MustCompile("^[a-z0-9][a-z0-9_-]{0,63}$")
var ErrUnknown = errors.New("unknown action outcome")
var ErrConflict = errors.New("job ID already bound to different request")

func Disjoint(input, work string) error {
	a, err := filepath.Abs(input)
	if err != nil {
		return err
	}
	a, err = filepath.EvalSymlinks(a)
	if err != nil {
		return err
	}
	b, err := filepath.Abs(work)
	if err != nil {
		return err
	}
	// Resolve the nearest existing parent without creating anything inside input.
	var suffix []string
	for {
		if _, err = os.Lstat(b); err == nil {
			break
		} else if !os.IsNotExist(err) {
			return err
		}
		parent := filepath.Dir(b)
		if b == parent {
			return errors.New("no parent directory")
		}
		suffix = append(suffix, filepath.Base(b))
		b = parent
	}
	b, err = filepath.EvalSymlinks(b)
	if err != nil {
		return err
	}
	for i := len(suffix) - 1; i >= 0; i-- {
		b = filepath.Join(b, suffix[i])
	}
	for _, pair := range [][2]string{{a, b}, {b, a}} {
		src, dst := strings.ToLower(pair[0]), strings.ToLower(pair[1])
		rel, e := filepath.Rel(src, dst)
		if e == nil && (rel == "." || filepath.IsLocal(rel)) {
			return errors.New("input and work directories must be disjoint")
		}
	}
	return nil
}

func Open(dir string) (Store, error) {
	if dir == "" {
		return Store{}, errors.New("missing work directory")
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return Store{}, err
	}
	if err = os.MkdirAll(abs, 0700); err != nil {
		return Store{}, err
	}
	abs, err = filepath.EvalSymlinks(abs)
	return Store{abs}, err
}
func (s Store) job(id string) (Job, error) {
	if !valid.MatchString(id) {
		return Job{}, errors.New("job ID requires 1..64 lowercase ASCII letters, digits, _ or - and alphanumeric start")
	}
	return Job{filepath.Join(s.Dir, "job-"+id)}, nil
}

func (j Job) Write(name string, b []byte) error {
	if name == "." || !filepath.IsLocal(name) || filepath.Base(name) != name {
		return errors.New("invalid artifact name")
	}
	f, err := os.OpenFile(filepath.Join(j.Dir, name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	return errors.Join(err, f.Close())
}

func (j Job) JSON(name string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return j.Write(name, append(b, '\n'))
}

func (j Job) Read(name string) ([]byte, error) {
	if filepath.Base(name) != name || !filepath.IsLocal(name) {
		return nil, errors.New("invalid artifact name")
	}
	info, err := os.Lstat(j.Dir)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, errors.New("untrusted job directory")
	}
	root, err := os.OpenRoot(j.Dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err = f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > 32<<20 {
		return nil, errors.New("invalid artifact")
	}
	return io.ReadAll(io.LimitReader(f, 32<<20))
}

func (s Store) Status(id string) (Status, error) {
	j, err := s.job(id)
	if err != nil {
		return Status{}, err
	}
	b, err := j.Read("intent.json")
	var i Intent
	if err != nil || json.Unmarshal(b, &i) != nil || i.ID != id {
		if _, e := os.Lstat(j.Dir); e != nil {
			return Status{}, e
		}
		return Status{Intent: Intent{ID: id}, State: "in_flight_or_unknown"}, nil
	}
	b, err = j.Read("result.json")
	var st Status
	if err != nil || json.Unmarshal(b, &st) != nil || st.Intent != i || (st.State != "verified" && st.State != "failed" && st.State != "cancelled" && st.State != "in_flight_or_unknown") {
		return Status{Intent: i, State: "in_flight_or_unknown"}, nil
	}
	return st, nil
}

func (s Store) Verified(id, op string) (Job, error) {
	st, err := s.Status(id)
	if err != nil {
		return Job{}, err
	}
	if st.State != "verified" || st.Op != op {
		return Job{}, fmt.Errorf("requires verified %s", op)
	}
	return s.job(id)
}

func (s Store) Run(id, op string, request any, execute func(Job) (any, error)) (Status, error) {
	j, err := s.job(id)
	if err != nil {
		return Status{}, err
	}
	b, err := json.Marshal(request)
	if err != nil {
		return Status{}, err
	}
	h := sha256.Sum256(b)
	i := Intent{id, op, hex.EncodeToString(h[:]), time.Now().UTC()}
	if err = os.Mkdir(j.Dir, 0700); os.IsExist(err) {
		st, e := s.Status(id)
		if e != nil {
			return st, e
		}
		if st.Hash != "" && (st.Hash != i.Hash || st.Op != op) {
			return st, ErrConflict
		}
		return st, nil
	} else if err != nil {
		return Status{}, err
	}
	if err := j.JSON("intent.json", i); err != nil {
		return Status{}, err
	}
	result, runErr := execute(j)
	st := Status{Intent: i, State: "verified"}
	if runErr != nil {
		st.State = "failed"
		if errors.Is(runErr, context.Canceled) {
			st.State = "cancelled"
		}
		if errors.Is(runErr, ErrUnknown) {
			st.State = "in_flight_or_unknown"
		}
		st.Message = runErr.Error()
	} else {
		st.Result, err = json.Marshal(result)
		if err != nil {
			return Status{}, err
		}
	}
	// Readers treat any torn JSON as unknown, never as a retry signal.
	if err := j.JSON("result.json", st); err != nil {
		return Status{}, err
	}
	return st, nil
}
