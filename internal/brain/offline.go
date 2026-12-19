package brain

import (
	"context"
	"fmt"
	"io/fs"
	"math"
	"path"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// MinScore is the share of the question's words a note must contain to be used as an answer.
const MinScore = 0.5

var (
	stop = map[string]bool{}

	blankLine = regexp.MustCompile(`\n\s*\n`)
	greeting  = regexp.MustCompile(`^(hi|hello|hey|good (morning|afternoon|evening))( clipon)?$`)
	timeAsk   = regexp.MustCompile(`\bwhat('s| is)? the time\b|\bwhat time is it\b`)
	dateAsk   = regexp.MustCompile(`\b(today'?s date|what('s| is) the date|what day is it)\b`)
	calcPre   = regexp.MustCompile(`^(what is|what's|calculate|calc)\s+`)
	calcOnly  = regexp.MustCompile(`^[\d\s+\-*/().%]+$`)
	hasDigit  = regexp.MustCompile(`\d`)
)

func init() {
	for _, w := range strings.Fields(`a an and are as at be by for from has have how i in is it of on or
		that the this to was what when where which who why with you your me my do does can about tell
		know get`) {
		stop[w] = true
	}
}

type chunk struct {
	source string
	text   string
	terms  map[string]bool
}

// Offline answers from your notes (.md and .txt) and a few fixed rules. It needs no model and no
// network. It is keyword search, not a language model.
type Offline struct {
	chunks []chunk
	idf    map[string]float64
}

// NewOffline loads every .md and .txt file in fsys. A nil or unreadable fsys gives an empty brain.
func NewOffline(fsys fs.FS) *Offline {
	o := &Offline{}
	if fsys != nil {
		_ = fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			ext := strings.ToLower(path.Ext(p))
			if ext != ".md" && ext != ".txt" {
				return nil
			}
			if data, err := fs.ReadFile(fsys, p); err == nil {
				o.add(path.Base(p), string(data))
			}
			return nil
		})
	}
	o.buildIDF()
	return o
}

// Chunks returns how many pieces of notes are loaded.
func (o *Offline) Chunks() int { return len(o.chunks) }

// Name implements Brain.
func (o *Offline) Name() string { return "offline" }

func tokens(text string) []string {
	words := strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !(unicode.IsLetter(r) || unicode.IsDigit(r) || r == '\'')
	})
	out := words[:0]
	for _, w := range words {
		if !stop[w] {
			out = append(out, w)
		}
	}
	return out
}

func (o *Offline) add(source, text string) {
	title := ""
	for _, block := range blankLine.Split(text, -1) {
		block = strings.TrimSpace(block)
		if strings.HasPrefix(block, "#") && !strings.Contains(block, "\n") {
			title = strings.TrimSpace(strings.TrimLeft(block, "# "))
			continue
		}
		if utf8.RuneCountInString(block) < 20 {
			continue
		}
		body := block
		if title != "" {
			body = title + ": " + block
		}
		c := chunk{source: source, text: body, terms: map[string]bool{}}
		for _, t := range tokens(body) {
			c.terms[t] = true
		}
		o.chunks = append(o.chunks, c)
	}
}

func (o *Offline) buildIDF() {
	df := map[string]int{}
	for _, c := range o.chunks {
		for t := range c.terms {
			df[t]++
		}
	}
	n := float64(len(o.chunks))
	o.idf = make(map[string]float64, len(df))
	for t, d := range df {
		o.idf[t] = math.Log((1+n)/(1+float64(d))) + 1
	}
}

// search scores each chunk by the share of the question's (idf-weighted) words it contains.
func (o *Offline) search(query string) (float64, chunk) {
	q := map[string]bool{}
	for _, t := range tokens(query) {
		if _, known := o.idf[t]; known {
			q[t] = true
		}
	}
	if len(q) == 0 {
		return 0, chunk{}
	}
	total := 0.0
	for t := range q {
		total += o.idf[t]
	}
	best, bestChunk := 0.0, chunk{}
	for _, c := range o.chunks {
		score := 0.0
		for t := range q {
			if c.terms[t] {
				score += o.idf[t]
			}
		}
		if score/total > best {
			best, bestChunk = score/total, c
		}
	}
	return best, bestChunk
}

// Reply implements Brain.
func (o *Offline) Reply(_ context.Context, _ []Message, message string) (string, error) {
	text := strings.TrimSpace(message)
	low := strings.TrimRight(strings.ToLower(text), "?!. ")
	now := time.Now()
	switch {
	case greeting.MatchString(low):
		return "Hello! Ask me something, or type 'help'.", nil
	case low == "help":
		return "I answer from the notes in my notes folder, do simple arithmetic " +
			"(try '12 * (3 + 4)'), and tell the time. Add .md or .txt files to teach me more.", nil
	case timeAsk.MatchString(low):
		return "It is " + now.Format("15:04") + " on this device.", nil
	case dateAsk.MatchString(low):
		return "Today is " + now.Format("Monday 02 January 2006") + ".", nil
	}
	expr := calcPre.ReplaceAllString(low, "")
	if calcOnly.MatchString(expr) && hasDigit.MatchString(expr) {
		v, err := SafeEval(expr)
		if err != nil {
			return fmt.Sprintf("I could not work that out (%v).", err), nil
		}
		return expr + " = " + FormatNumber(v), nil
	}
	if score, c := o.search(text); score >= MinScore {
		return c.text + "\n\n(from " + c.source + ")", nil
	}
	return "I do not know that. I am the offline brain, so I only know what is in my notes. " +
		"Add a note file, or connect a local or online model.", nil
}
