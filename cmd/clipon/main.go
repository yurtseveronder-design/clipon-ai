// Command clipon is a tiny personal chatbox: clipon serve | chat | doctor.
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/yurtseveronder-design/clipon-ai/internal/engine"
	"github.com/yurtseveronder-design/clipon-ai/internal/server"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "0.2.0"

const usage = `clipon %s - a tiny personal chatbox

Usage:
  clipon serve  [flags]   serve the chat page (default http://127.0.0.1:8000)
  clipon chat   [flags]   chat in the terminal
  clipon doctor [flags]   show what is available and the size on disk
  clipon version

Flags (all commands):
  --brain auto|offline|local|online   auto = local model if one is running, else offline.
                                      online is never chosen automatically.
  --notes DIR        folder of .md/.txt notes (default ./notes, else built-in sample)
  --model NAME       model name for local/online brains
  --local-url URL    OpenAI-compatible URL (default http://127.0.0.1:8080/v1)
  --online-url URL   OpenAI-compatible URL for the online brain

Flags (serve):
  --host HOST        default 127.0.0.1 (a non-local host requires --token)
  --port PORT        default 8000
  --token TOKEN      shared secret for the API
  --verbose          log requests
`

type options struct {
	brain, notes, model, localURL, onlineURL string
	host, token                              string
	port                                     int
	verbose                                  bool
}

func parse(name string, args []string) (*options, error) {
	o := &options{}
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&o.brain, "brain", "auto", "")
	fs.StringVar(&o.notes, "notes", "", "")
	fs.StringVar(&o.model, "model", "", "")
	fs.StringVar(&o.localURL, "local-url", "", "")
	fs.StringVar(&o.onlineURL, "online-url", "", "")
	fs.StringVar(&o.host, "host", "127.0.0.1", "")
	fs.IntVar(&o.port, "port", 8000, "")
	fs.StringVar(&o.token, "token", "", "")
	fs.BoolVar(&o.verbose, "verbose", false, "")
	if err := fs.Parse(args); err != nil {
		return nil, err
	}
	return o, nil
}

func (o *options) engine() (*engine.Engine, error) {
	cfg := engine.Config{
		Mode: o.brain, LocalURL: o.localURL, OnlineURL: o.onlineURL, Model: o.model,
	}
	if o.notes != "" {
		cfg.Notes = os.DirFS(o.notes)
	}
	return engine.New(cfg)
}

func isLocal(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func main() { os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr)) }

func run(args []string, in io.Reader, out, errOut io.Writer) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		fmt.Fprintf(out, usage, version)
		return 0
	}
	cmd := args[0]
	if cmd == "version" || cmd == "--version" {
		fmt.Fprintln(out, "clipon", version)
		return 0
	}
	o, err := parse(cmd, args[1:])
	if err != nil {
		fmt.Fprintf(errOut, "clipon: %v\n\n%s", err, fmt.Sprintf(usage, version))
		return 2
	}
	var code int
	switch cmd {
	case "serve":
		code = serve(o, out, errOut)
	case "chat":
		code = chat(o, in, out, errOut)
	case "doctor":
		code = doctor(o, out, errOut)
	default:
		fmt.Fprintf(errOut, "clipon: unknown command %q\n\n%s", cmd, fmt.Sprintf(usage, version))
		return 2
	}
	return code
}

func setupFailed(err error, errOut io.Writer) int {
	var se *engine.SetupError
	if errors.As(err, &se) {
		fmt.Fprintf(errOut, "Setup problem: %v\n", se)
	} else {
		fmt.Fprintf(errOut, "clipon: %v\n", err)
	}
	return 2
}

func serve(o *options, out, errOut io.Writer) int {
	if !isLocal(o.host) && o.token == "" {
		fmt.Fprintln(errOut, "Refusing to listen on a non-local address without --token.")
		return 2
	}
	eng, err := o.engine()
	if err != nil {
		return setupFailed(err, errOut)
	}
	addr := net.JoinHostPort(o.host, strconv.Itoa(o.port))
	srv := &http.Server{
		Addr:              addr,
		Handler:           server.New(eng, o.token, o.verbose).Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      150 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	suffix := ""
	if o.token != "" {
		suffix = "/?token=" + o.token
	}
	fmt.Fprintf(out, "clipon is listening on http://%s%s  (Ctrl+C to stop)\n", addr, suffix)
	if !isLocal(o.host) {
		fmt.Fprintln(out, "Note: traffic is plain HTTP. Use this only on a network you trust.")
	}
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		fmt.Fprintf(errOut, "clipon: %v\n", err)
		return 1
	}
	return 0
}

func chat(o *options, in io.Reader, out, errOut io.Writer) int {
	eng, err := o.engine()
	if err != nil {
		return setupFailed(err, errOut)
	}
	fmt.Fprintln(out, "clipon chat. Type 'exit' to leave.")
	sc := bufio.NewScanner(in)
	for {
		fmt.Fprint(out, "you> ")
		if !sc.Scan() {
			fmt.Fprintln(out)
			return 0
		}
		line := strings.TrimSpace(sc.Text())
		if l := strings.ToLower(line); l == "exit" || l == "quit" {
			return 0
		}
		if line == "" {
			continue
		}
		r := eng.Ask(context.Background(), "terminal", line)
		note := ""
		if r.Note != "" {
			note = "  [" + r.Note + "]"
		}
		fmt.Fprintf(out, "%s> %s%s\n", r.Brain, r.Text, note)
	}
}

func doctor(o *options, out, errOut io.Writer) int {
	eng, err := o.engine()
	if err != nil {
		return setupFailed(err, errOut)
	}
	fmt.Fprintf(out, "clipon %s (%s, %s/%s)\n", version, runtime.Version(), runtime.GOOS, runtime.GOARCH)
	if exe, err := os.Executable(); err == nil {
		if st, err := os.Stat(exe); err == nil {
			fmt.Fprintf(out, "program size on disk: %.2f MiB (one file, no other dependencies)\n",
				float64(st.Size())/(1<<20))
		}
	}
	fmt.Fprintf(out, "offline brain: ready, %d note chunk(s) loaded\n", eng.Notes())
	found := "not found"
	if eng.Local().Available(context.Background(), 2*time.Second) {
		found = "reachable"
	}
	fmt.Fprintf(out, "local model:   %s at %s\n", found, eng.Local().BaseURL())
	fmt.Fprintln(out, "online model:  off unless you run with --brain online and set CLIPON_API_KEY")
	return 0
}
