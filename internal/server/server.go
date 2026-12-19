// Package server serves the chat page and a small JSON API.
package server

import (
	"crypto/subtle"
	_ "embed"
	"encoding/json"
	"log"
	"net/http"
	"strings"

	"github.com/yurtseveronder-design/clipon-ai/internal/engine"
)

//go:embed index.html
var page []byte

const maxBody = 16 * 1024

// Server wires an Engine to HTTP.
type Server struct {
	eng     *engine.Engine
	token   string
	verbose bool
}

// New makes a Server. If token is not empty, the API requires it in the X-Clipon-Token header.
func New(eng *engine.Engine, token string, verbose bool) *Server {
	return &Server{eng: eng, token: token, verbose: verbose}
}

// Handler returns the routes.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.page)
	mux.HandleFunc("GET /api/status", s.status)
	mux.HandleFunc("POST /api/chat", s.chat)
	for _, path := range []string{"/api/status", "/api/chat"} {
		mux.HandleFunc(path, func(w http.ResponseWriter, _ *http.Request) {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		})
	}
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
	})
	return s.log(mux)
}

func (s *Server) log(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.verbose {
			log.Printf("%s %s", r.Method, r.URL.Path)
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) authorised(r *http.Request) bool {
	if s.token == "" {
		return true
	}
	return subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Clipon-Token")), []byte(s.token)) == 1
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) page(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(page)
}

func (s *Server) status(w http.ResponseWriter, r *http.Request) {
	if !s.authorised(r) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "token required"})
		return
	}
	writeJSON(w, http.StatusOK, s.eng.Status(r.Context()))
}

func (s *Server) chat(w http.ResponseWriter, r *http.Request) {
	if !s.authorised(r) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "token required"})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBody)
	var in struct {
		Message string `json:"message"`
		Session string `json:"session"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || strings.TrimSpace(in.Message) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": `send JSON like {"message": "hi"}`})
		return
	}
	session := in.Session
	if session == "" {
		session = "default"
	}
	if r := []rune(session); len(r) > 64 {
		session = string(r[:64])
	}
	writeJSON(w, http.StatusOK, s.eng.Ask(r.Context(), session, strings.TrimSpace(in.Message)))
}
