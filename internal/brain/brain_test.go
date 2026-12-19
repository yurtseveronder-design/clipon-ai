package brain

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

func TestSafeEvalAccepts(t *testing.T) {
	cases := map[string]float64{
		"12 * (3 + 4)": 84,
		"-2 ** 2":      -4,
		"10 / 4":       2.5,
		"2 ** -1":      0.5,
		"7 // 2":       3,
		"-7 % 3":       2,
		"1.5 + 1.5":    3,
		" ( 2 ) ":      2,
	}
	for expr, want := range cases {
		got, err := SafeEval(expr)
		if err != nil || got != want {
			t.Errorf("%q = %v, %v; want %v", expr, got, err, want)
		}
	}
}

func TestSafeEvalRejects(t *testing.T) {
	for _, bad := range []string{
		"__import__('os').system('id')", "open('x')", "1 if 1 else 2", "(1).real", "2 ** 1000",
		"1 / 0", "5 % 0", "9" + strings.Repeat("9", 200), "[1]", "", "(", "1 +", "1.2.3", "2 ** 2 ** 2 )",
	} {
		if _, err := SafeEval(bad); err == nil {
			t.Errorf("should reject %q", bad)
		}
	}
}

func notes() *Offline {
	return NewOffline(fstest.MapFS{
		"about.md": {Data: []byte("# About clipon\n\nClipon is a tiny personal chatbox. " +
			"It has three brains.\n\nTo teach the offline brain something new, put a file in the notes folder.\n")},
		"tr.txt":    {Data: []byte("Kedim çok tatlıdır ve sütü çok sever.\n")},
		"ignore.go": {Data: []byte("package main // not a note, long enough to count as a chunk")},
	})
}

func ask(t *testing.T, o *Offline, q string) string {
	t.Helper()
	s, err := o.Reply(context.Background(), nil, q)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestOfflineLoadsOnlyNotes(t *testing.T) {
	if got := notes().Chunks(); got != 3 {
		t.Fatalf("chunks = %d, want 3 (the .go file must be ignored)", got)
	}
}

func TestOfflineFindsNotes(t *testing.T) {
	o := notes()
	for _, q := range []string{"what is clipon?", "Tell me about clipon", "what are the three brains"} {
		if !strings.Contains(ask(t, o, q), "(from about.md)") {
			t.Errorf("no note found for %q", q)
		}
	}
	if !strings.Contains(ask(t, o, "How do I teach it something new?"), "notes folder") {
		t.Error("teaching question not answered from the note")
	}
}

func TestOfflineWorksWithOtherAlphabets(t *testing.T) {
	if !strings.Contains(ask(t, notes(), "kedim ne sever?"), "tr.txt") {
		t.Error("Turkish note not found")
	}
}

func TestOfflineAdmitsIgnorance(t *testing.T) {
	o := notes()
	for _, q := range []string{"What is the capital of Mongolia?", "tell me a joke", "what is the weather today"} {
		if !strings.Contains(ask(t, o, q), "do not know") {
			t.Errorf("should not know %q", q)
		}
	}
}

func TestOfflineRules(t *testing.T) {
	o := notes()
	if !strings.Contains(ask(t, o, "hello"), "Hello") {
		t.Error("greeting")
	}
	if got := ask(t, o, "what is 2 + 3?"); got != "2 + 3 = 5" {
		t.Errorf("calc = %q", got)
	}
	if got := ask(t, o, "10 / 4"); got != "10 / 4 = 2.5" {
		t.Errorf("calc = %q", got)
	}
	if !strings.Contains(ask(t, o, "help"), "notes folder") {
		t.Error("help")
	}
	if got := ask(t, o, "what time is it?"); !strings.Contains(got, ":") {
		t.Errorf("time = %q", got)
	}
	if !strings.Contains(ask(t, o, "1/0"), "could not") {
		t.Error("division by zero should be explained, not crash")
	}
}

func TestOfflineWithNoNotes(t *testing.T) {
	if !strings.Contains(ask(t, NewOffline(nil), "tell me about llamas"), "do not know") {
		t.Error("empty brain should admit ignorance")
	}
}

func fakeModel(t *testing.T, key *string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/models" {
			_, _ = w.Write([]byte(`{"data":[]}`))
			return
		}
		if key != nil {
			*key = r.Header.Get("Authorization")
		}
		var p struct {
			Messages []Message `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&p)
		switch p.Messages[len(p.Messages)-1].Content {
		case "explode":
			w.WriteHeader(http.StatusInternalServerError)
		case "garbage":
			_, _ = w.Write([]byte(`not json`))
		default:
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":" from the fake model "}}]}`))
		}
	}))
}

func TestHTTPBrain(t *testing.T) {
	var auth string
	srv := fakeModel(t, &auth)
	defer srv.Close()
	h := NewHTTP("online", srv.URL+"/v1/", "m", "sekret-123", 5*time.Second)
	ctx := context.Background()
	if !h.Available(ctx, time.Second) {
		t.Fatal("should be available")
	}
	got, err := h.Reply(ctx, []Message{{Role: "user", Content: "earlier"}}, "hello")
	if err != nil || got != "from the fake model" {
		t.Fatalf("got %q, %v", got, err)
	}
	if auth != "Bearer sekret-123" {
		t.Errorf("auth header = %q", auth)
	}
	for _, msg := range []string{"explode", "garbage"} {
		_, err := h.Reply(ctx, nil, msg)
		if err == nil || strings.Contains(err.Error(), "sekret-123") || strings.Contains(err.Error(), srv.URL) {
			t.Errorf("%s: want a clean error, got %v", msg, err)
		}
	}
}

func TestHTTPBrainUnreachable(t *testing.T) {
	h := NewHTTP("local", "http://127.0.0.1:1/v1", "", "", time.Second)
	if h.Available(context.Background(), 500*time.Millisecond) {
		t.Error("should not be available")
	}
	_, err := h.Reply(context.Background(), nil, "hi")
	if err == nil || strings.Contains(err.Error(), "127.0.0.1") {
		t.Errorf("want a clean error, got %v", err)
	}
}
