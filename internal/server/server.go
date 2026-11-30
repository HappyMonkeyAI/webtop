package server

import (
	"compress/gzip"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/HappyMonkeyAI/webtop/internal/collect"
	"github.com/HappyMonkeyAI/webtop/internal/config"
	"github.com/HappyMonkeyAI/webtop/web"
)

const cookieName = "webtop_auth"

// Source is the subset of the hub the HTTP layer needs.
type Source interface {
	ConfigJSON() []byte
	Snapshot() *collect.Sample
	Subscribe() (<-chan []byte, []byte, func())
}

type Server struct {
	source   Source
	tokenHex string
	hasToken bool
	mux      *http.ServeMux
}

func New(cfg config.Config, src Source) *Server {
	s := &Server{source: src}
	if cfg.Token != "" {
		sum := sha256.Sum256([]byte(cfg.Token))
		s.tokenHex = hex.EncodeToString(sum[:])
		s.hasToken = true
	}

	s.mux = http.NewServeMux()
	s.mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = io.WriteString(w, `{"status":"ok"}`)
	})
	s.mux.HandleFunc("GET /api/config", s.auth(s.handleConfig))
	s.mux.HandleFunc("GET /api/snapshot", s.auth(s.handleSnapshot))
	s.mux.HandleFunc("GET /events", s.auth(s.handleEvents))
	s.mux.HandleFunc("GET /app.js", s.asset(web.AppJS, "text/javascript; charset=utf-8"))
	s.mux.HandleFunc("GET /style.css", s.asset(web.StyleCSS, "text/css; charset=utf-8"))
	s.mux.HandleFunc("GET /", s.auth(s.handleIndex))
	return s
}

func (s *Server) Handler() http.Handler {
	return security(gzipUnlessSSE(s.mux))
}

func (s *Server) auth(next http.HandlerFunc) http.HandlerFunc {
	if !s.hasToken {
		return next
	}
	return func(w http.ResponseWriter, r *http.Request) {
		if s.authorized(r) {
			next(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		http.Error(w, "unauthorized — open /?token=… once", http.StatusUnauthorized)
	}
}

func (s *Server) authorized(r *http.Request) bool {
	tok := r.URL.Query().Get("token")
	if tok == "" {
		tok = r.Header.Get("X-Webtop-Token")
	}
	if tok != "" && s.validToken(tok) {
		return true
	}
	if c, err := r.Cookie(cookieName); err == nil && s.validTokenHash(c.Value) {
		return true
	}
	return false
}

func (s *Server) validToken(tok string) bool {
	sum := sha256.Sum256([]byte(tok))
	return s.validTokenHash(hex.EncodeToString(sum[:]))
}

func (s *Server) validTokenHash(h string) bool {
	return subtle.ConstantTimeCompare([]byte(h), []byte(s.tokenHex)) == 1
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if tok := r.URL.Query().Get("token"); tok != "" {
		if !s.validToken(tok) {
			http.Error(w, "invalid token", http.StatusUnauthorized)
			return
		}
		http.SetCookie(w, &http.Cookie{
			Name:     cookieName,
			Value:    s.tokenHex,
			Path:     "/",
			MaxAge:   30 * 24 * 60 * 60,
			HttpOnly: true,
			SameSite: http.SameSiteStrictMode,
		})
		http.Redirect(w, r, "/", http.StatusFound)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(web.IndexHTML)
}

func (s *Server) handleConfig(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(s.source.ConfigJSON())
}

func (s *Server) handleSnapshot(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	smp := s.source.Snapshot()
	if smp == nil {
		_, _ = w.Write([]byte(`{"sample":null}`))
		return
	}
	b, err := json.Marshal(struct {
		Sample *collect.Sample `json:"sample"`
	}{smp})
	if err != nil {
		http.Error(w, "encode failed", http.StatusInternalServerError)
		return
	}
	_, _ = w.Write(b)
}

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	ch, hello, cancel := s.source.Subscribe()
	defer cancel()

	fmt.Fprintf(w, "event: hello\ndata: %s\n\n", hello)
	flusher.Flush()

	ping := time.NewTicker(15 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case msg, ok := <-ch:
			if !ok {
				return
			}
			fmt.Fprintf(w, "event: tick\ndata: %s\n\n", msg)
			flusher.Flush()
		case <-ping.C:
			_, _ = io.WriteString(w, ": ping\n\n")
			flusher.Flush()
		}
	}
}

func (s *Server) asset(data []byte, contentType string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(data)
	}
}

func security(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		next.ServeHTTP(w, r)
	})
}

func gzipUnlessSSE(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/events" || !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Content-Encoding", "gzip")
		w.Header().Add("Vary", "Accept-Encoding")
		gz := gzip.NewWriter(w)
		defer gz.Close()
		next.ServeHTTP(&gzipResponseWriter{ResponseWriter: w, gz: gz}, r)
	})
}

type gzipResponseWriter struct {
	http.ResponseWriter
	gz *gzip.Writer
}

func (g *gzipResponseWriter) Write(b []byte) (int, error) {
	return g.gz.Write(b)
}
