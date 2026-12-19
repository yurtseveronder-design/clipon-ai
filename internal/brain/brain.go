// Package brain holds the interchangeable "brains": an offline notes search, and a client for any
// OpenAI-compatible chat endpoint (a local llama.cpp or Ollama server, or a hosted API).
package brain

import "context"

// SystemPrompt is sent to language-model brains.
const SystemPrompt = "You are Clipon, a small personal assistant running on a pocket device. " +
	"Keep answers short and plain. If you do not know, say so."

// Message is one chat turn.
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// Brain answers a message given the recent history.
type Brain interface {
	Name() string
	Reply(ctx context.Context, history []Message, message string) (string, error)
}

// Error means a brain could not produce an answer. Its text never contains secrets.
type Error struct{ Msg string }

func (e *Error) Error() string { return e.Msg }
