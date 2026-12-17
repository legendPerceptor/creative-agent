// Package publishing describes a local draft and a fail-closed, pure release gate.
// The runtime intentionally exposes no network uploader or grant issuance tool.
package publishing

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

type Metadata struct {
	Platform    string `json:"platform"`
	Account     string `json:"account"`
	Title       string `json:"title"`
	Body        string `json:"body"`
	Visibility  string `json:"visibility"`
	Schedule    string `json:"schedule,omitempty"`
	CoverSHA256 string `json:"cover_sha256,omitempty"`
}

type Draft struct {
	Metadata
	MediaSHA256 string `json:"media_sha256"`
	Fingerprint string `json:"fingerprint"`
}

func validHash(s string) bool {
	b, e := hex.DecodeString(s)
	return e == nil && len(b) == 32 && strings.ToLower(s) == s
}
func Prepare(m Metadata, media string) (Draft, error) {
	if !validHash(media) || m.CoverSHA256 != "" && !validHash(m.CoverSHA256) {
		return Draft{}, errors.New("invalid media or cover digest")
	}
	for _, s := range []string{m.Platform, m.Account, m.Title} {
		if strings.TrimSpace(s) == "" || len(s) > 500 {
			return Draft{}, errors.New("platform, account and title must be 1..500 bytes")
		}
	}
	if len(m.Body) > 32768 {
		return Draft{}, errors.New("body too long")
	}
	switch m.Visibility {
	case "private", "unlisted", "public":
	default:
		return Draft{}, errors.New("unknown visibility")
	}
	if m.Schedule != "" {
		if _, e := time.Parse(time.RFC3339, m.Schedule); e != nil {
			return Draft{}, errors.New("expected RFC3339 schedule with timezone")
		}
	}
	d := Draft{Metadata: m, MediaSHA256: media}
	b, err := json.Marshal(d)
	if err != nil {
		return Draft{}, err
	}
	h := sha256.Sum256(b)
	d.Fingerprint = hex.EncodeToString(h[:])
	return d, nil
}

// Grant must be supplied by a trusted host. The digest binds fields, it is
// deliberately not treated as proof that the operator gave consent.
type Grant struct {
	IntentID    string
	Fingerprint string
	Scope       string
	Expires     time.Time
}
type State struct {
	IntentID        string
	Phase           string
	RemoteID        string
	CurrentSHA256   string
	QualityVerified bool
}
type Decision struct {
	Step           string
	IdempotencyKey string
}

func Next(d Draft, s State, g Grant, now time.Time) (Decision, error) {
	stop := func(step string) (Decision, error) { return Decision{Step: step}, nil }
	if s.IntentID == "" {
		return Decision{}, errors.New("missing publication intent ID")
	}
	switch s.Phase {
	case "sending", "unknown", "processing", "scheduled":
		return stop("reconcile")
	case "published":
		if s.RemoteID == "" {
			return stop("reconcile")
		}
		return stop("done")
	case "local", "draft_verified":
	default:
		return stop("pause")
	}
	expected, e := Prepare(d.Metadata, d.MediaSHA256)
	if e != nil || expected.Fingerprint != d.Fingerprint || s.CurrentSHA256 != d.MediaSHA256 {
		return stop("refresh")
	}
	if !s.QualityVerified {
		return stop("review")
	}
	scope := "upload"
	if s.Phase == "draft_verified" {
		if s.RemoteID == "" {
			return stop("reconcile")
		}
		scope = "commit"
	}
	if g.Scope != scope || g.Fingerprint != d.Fingerprint || g.IntentID != s.IntentID || !now.Before(g.Expires) {
		return stop("wait_for_grant")
	}
	b, _ := json.Marshal([]string{s.IntentID, d.Fingerprint, scope, s.RemoteID})
	key := sha256.Sum256(b)
	return Decision{scope, hex.EncodeToString(key[:])}, nil
}
