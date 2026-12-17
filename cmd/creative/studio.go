package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"creative-runtime/internal/agent"
)

func deskHandler(d *agent.Desk, addr, prefix string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		if r.Host != addr || r.Method != "GET" || !strings.HasPrefix(r.URL.Path, prefix) || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			http.NotFound(w, r)
			return
		}
		name := strings.TrimPrefix(r.URL.Path, prefix)
		kind, b, err := d.Read(r.Context(), name)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				http.NotFound(w, r)
			} else {
				http.Error(w, "preview unavailable", 409)
			}
			return
		}
		w.Header().Set("Content-Type", kind)
		_, _ = w.Write(b)
	})
}
func studio(ctx context.Context, h *agent.Host, id string) error {
	d, e := h.Desk(id)
	if e != nil {
		return e
	}
	var token [24]byte
	if _, e = rand.Read(token[:]); e != nil {
		return e
	}
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		return e
	}
	defer l.Close()
	prefix := "/" + hex.EncodeToString(token[:]) + "/"
	addr := l.Addr().String()
	srv := http.Server{Handler: deskHandler(d, addr, prefix), ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 30 * time.Second, WriteTimeout: 120 * time.Second}
	stop := context.AfterFunc(ctx, func() { _ = srv.Close() })
	defer stop()
	fmt.Println("http://" + addr + prefix)
	e = srv.Serve(l)
	if errors.Is(e, http.ErrServerClosed) {
		return nil
	}
	return e
}
