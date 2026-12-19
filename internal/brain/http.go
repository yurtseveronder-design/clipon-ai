package brain

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// HTTP talks to any OpenAI-compatible chat endpoint: llama.cpp's llama-server, Ollama, or a
// hosted API.
type HTTP struct {
	name    string
	baseURL string
	model   string
	apiKey  string
	client  *http.Client
}

// NewHTTP makes a client. baseURL should end in /v1 (a trailing slash is fine).
func NewHTTP(name, baseURL, model, apiKey string, timeout time.Duration) *HTTP {
	return &HTTP{
		name:    name,
		baseURL: strings.TrimRight(baseURL, "/"),
		model:   model,
		apiKey:  apiKey,
		client:  &http.Client{Timeout: timeout},
	}
}

// Name implements Brain.
func (h *HTTP) Name() string { return h.name }

// BaseURL is where this brain sends requests.
func (h *HTTP) BaseURL() string { return h.baseURL }

func (h *HTTP) request(ctx context.Context, method, url string, body io.Reader) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, url, body)
	if err != nil {
		return nil, &Error{h.name + " brain: bad URL"}
	}
	req.Header.Set("Content-Type", "application/json")
	if h.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+h.apiKey)
	}
	return req, nil
}

// Available reports whether the endpoint answers within the timeout.
func (h *HTTP) Available(ctx context.Context, timeout time.Duration) bool {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := h.request(ctx, http.MethodGet, h.baseURL+"/models", nil)
	if err != nil {
		return false
	}
	resp, err := h.client.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	return resp.StatusCode == http.StatusOK
}

// Reply implements Brain.
func (h *HTTP) Reply(ctx context.Context, history []Message, message string) (string, error) {
	msgs := append([]Message{{Role: "system", Content: SystemPrompt}}, history...)
	msgs = append(msgs, Message{Role: "user", Content: message})
	payload := struct {
		Model       string    `json:"model,omitempty"`
		Messages    []Message `json:"messages"`
		MaxTokens   int       `json:"max_tokens"`
		Temperature float64   `json:"temperature"`
	}{h.model, msgs, 512, 0.3}
	data, err := json.Marshal(payload)
	if err != nil {
		return "", &Error{h.name + " brain: could not build the request"}
	}
	req, err := h.request(ctx, http.MethodPost, h.baseURL+"/chat/completions", bytes.NewReader(data))
	if err != nil {
		return "", err
	}
	resp, err := h.client.Do(req)
	if err != nil {
		// The error text from net/http contains the URL, so it is not passed on.
		return "", &Error{h.name + " brain unreachable"}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
		return "", &Error{fmt.Sprintf("%s brain: HTTP %d", h.name, resp.StatusCode)}
	}
	var out struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out); err != nil || len(out.Choices) == 0 {
		return "", &Error{h.name + " brain sent an unexpected reply"}
	}
	return strings.TrimSpace(out.Choices[0].Message.Content), nil
}
