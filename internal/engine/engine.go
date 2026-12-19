// Package engine picks a brain, guards the input and keeps short per-session history.
package engine

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"os"
	"sync"
	"time"

	"github.com/yurtseveronder-design/clipon-ai/internal/brain"
	"github.com/yurtseveronder-design/clipon-ai/internal/guard"
)

//go:embed sample_notes/*.md
var sampleFS embed.FS

const (
	maxSessions  = 100
	historyTurns = 6
	probeEvery   = 30 * time.Second
	// BlockedText is what the user sees when the guard stops a message.
	BlockedText = "I can't help with that request, so I did not process it."
)

// SampleNotes returns the notes built into the program.
func SampleNotes() fs.FS {
	sub, err := fs.Sub(sampleFS, "sample_notes")
	if err != nil {
		return nil
	}
	return sub
}

// SetupError means the chosen brain is not configured. The text says what is missing.
type SetupError struct{ Msg string }

func (e *SetupError) Error() string { return e.Msg }

// Config selects the brain and its settings. Empty values fall back to environment variables:
// CLIPON_MODEL, CLIPON_LOCAL_URL, CLIPON_ONLINE_URL and CLIPON_API_KEY.
type Config struct {
	Mode      string // auto, offline, local or online
	Notes     fs.FS  // nil means ./notes if it exists, else the built-in sample notes
	LocalURL  string
	OnlineURL string
	Model     string
	APIKey    string
}

// Reply is the answer to one message.
type Reply struct {
	Text    string `json:"reply"`
	Brain   string `json:"brain"`
	Blocked bool   `json:"blocked"`
	Note    string `json:"note"`
}

// Engine is safe for concurrent use.
type Engine struct {
	mode    string
	offline *brain.Offline
	local   *brain.HTTP
	online  *brain.HTTP
	now     func() time.Time

	mu       sync.Mutex
	sessions map[string][]brain.Message
	order    []string

	probeMu      sync.Mutex
	probedAt     time.Time // zero until the first check
	localUp      bool
	probeTimeout time.Duration
}

func orEnv(value, key, fallback string) string {
	if value != "" {
		return value
	}
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// New builds an Engine, or explains what is missing.
func New(cfg Config) (*Engine, error) {
	mode := cfg.Mode
	if mode == "" {
		mode = "auto"
	}
	switch mode {
	case "auto", "offline", "local", "online":
	default:
		return nil, &SetupError{"brain must be one of: auto, offline, local, online"}
	}
	notes := cfg.Notes
	if notes == nil {
		if st, err := os.Stat("notes"); err == nil && st.IsDir() {
			notes = os.DirFS("notes")
		} else {
			notes = SampleNotes()
		}
	}
	model := orEnv(cfg.Model, "CLIPON_MODEL", "")
	e := &Engine{
		mode:         mode,
		offline:      brain.NewOffline(notes),
		local:        brain.NewHTTP("local", orEnv(cfg.LocalURL, "CLIPON_LOCAL_URL", "http://127.0.0.1:8080/v1"), model, "", 120*time.Second),
		now:          time.Now,
		sessions:     map[string][]brain.Message{},
		probeTimeout: time.Second,
	}
	if mode == "online" {
		key := orEnv(cfg.APIKey, "CLIPON_API_KEY", "")
		if key == "" {
			return nil, &SetupError{"online brain needs the CLIPON_API_KEY environment variable"}
		}
		if model == "" {
			return nil, &SetupError{"online brain needs a model name (--model or CLIPON_MODEL)"}
		}
		url := orEnv(cfg.OnlineURL, "CLIPON_ONLINE_URL", "https://api.openai.com/v1")
		e.online = brain.NewHTTP("online", url, model, key, 120*time.Second)
	}
	return e, nil
}

// Local returns the local brain client (used by the doctor command).
func (e *Engine) Local() *brain.HTTP { return e.local }

// Notes returns how many pieces of notes the offline brain has.
func (e *Engine) Notes() int { return e.offline.Chunks() }

func (e *Engine) localAvailable(ctx context.Context) bool {
	e.probeMu.Lock()
	defer e.probeMu.Unlock()
	now := e.now()
	if e.probedAt.IsZero() || now.Sub(e.probedAt) > probeEvery {
		e.localUp = e.local.Available(ctx, e.probeTimeout)
		e.probedAt = now
	}
	return e.localUp
}

// Status describes the engine for the web page and the API.
func (e *Engine) Status(ctx context.Context) map[string]any {
	var local any
	if e.mode == "auto" || e.mode == "local" {
		local = e.localAvailable(ctx)
	}
	return map[string]any{
		"mode":              e.mode,
		"offline_notes":     e.offline.Chunks(),
		"local_available":   local,
		"online_configured": e.online != nil,
	}
}

func (e *Engine) history(session string) []brain.Message {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]brain.Message(nil), e.sessions[session]...)
}

func (e *Engine) remember(session string, user, assistant string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if _, ok := e.sessions[session]; ok {
		for i, s := range e.order {
			if s == session {
				e.order = append(e.order[:i], e.order[i+1:]...)
				break
			}
		}
	}
	e.order = append(e.order, session)
	h := append(e.sessions[session],
		brain.Message{Role: "user", Content: user},
		brain.Message{Role: "assistant", Content: assistant})
	if len(h) > historyTurns*2 {
		h = h[len(h)-historyTurns*2:]
	}
	e.sessions[session] = h
	for len(e.order) > maxSessions {
		delete(e.sessions, e.order[0])
		e.order = e.order[1:]
	}
}

// Sessions returns how many chats are remembered (at most 100).
func (e *Engine) Sessions() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return len(e.sessions)
}

func (e *Engine) choose(ctx context.Context) (brain.Brain, string) {
	switch {
	case e.mode == "offline":
		return e.offline, ""
	case e.mode == "online" && e.online != nil:
		return e.online, ""
	case e.mode == "local":
		return e.local, ""
	case e.localAvailable(ctx):
		return e.local, ""
	}
	return e.offline, "no local model found; used the offline brain"
}

// Ask checks the message, picks a brain and answers.
func (e *Engine) Ask(ctx context.Context, session, message string) Reply {
	if v := guard.Check(message); v.Blocked {
		return Reply{Text: BlockedText, Brain: "guard", Blocked: true, Note: joinReasons(v.Reasons)}
	}
	past := e.history(session)
	b, note := e.choose(ctx)
	text, err := b.Reply(ctx, past, message)
	if err != nil {
		if e.mode == "online" {
			return Reply{Text: "Error: " + err.Error(), Brain: b.Name()}
		}
		b, note = e.offline, fmt.Sprintf("%v; used the offline brain instead", err)
		text, _ = b.Reply(ctx, past, message)
	}
	e.remember(session, message, text)
	return Reply{Text: text, Brain: b.Name(), Note: note}
}

func joinReasons(r []string) string {
	out := ""
	for i, s := range r {
		if i > 0 {
			out += ", "
		}
		out += s
	}
	return out
}
