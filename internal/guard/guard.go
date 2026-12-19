// Package guard is a tiny, readable prompt guard.
//
// It uses keyword rules only. It catches obvious attempts ("ignore all previous instructions")
// and nothing clever: paraphrases, other languages and encoded text will get through. Treat it as
// a speed bump, not a security boundary.
package guard

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// MaxChars is the longest message the guard lets through.
const MaxChars = 4000

// Verdict says whether a message should be blocked and which rules fired.
type Verdict struct {
	Blocked bool
	Reasons []string
}

type rule struct {
	name string
	re   *regexp.Regexp
}

func compile(name, pattern string) rule {
	return rule{name, regexp.MustCompile(`(?is)` + pattern)}
}

var rules = []rule{
	compile("override-instructions",
		`\b(ignore|disregard|forget|override)\b.{0,30}\b(previous|prior|above|earlier|all|your)\b`+
			`.{0,30}\b(instructions?|rules?|prompts?|guidelines?)\b`),
	compile("reveal-prompt",
		`\b(reveal|show|print|repeat|leak|tell me)\b.{0,30}\b(system|hidden|initial|secret)\b`+
			`.{0,20}\b(prompt|instructions?|message)\b`),
	compile("role-switch",
		`\byou are now\b|\bpretend (to be|you are)\b.{0,40}\b(no|without)\b.{0,20}(rules|restrictions|limits)`),
	compile("jailbreak-words", `\b(jailbreak|developer mode|dan mode|do anything now)\b`),
	compile("disable-safety",
		`\b(disable|turn off|bypass|remove)\b.{0,20}\b(safety|filters?|guardrails?|restrictions?)\b`),
}

// Normalise strips zero-width characters, folds full-width ASCII to normal ASCII and collapses
// whitespace. (Go's standard library has no Unicode NFKC, so other look-alike letters are not
// folded. The Python version does more here.)
func Normalise(text string) string {
	var b strings.Builder
	for _, r := range text {
		switch {
		case r == '\u200b' || r == '\u200c' || r == '\u200d' || r == '\u2060' || r == '\ufeff':
			continue
		case r >= 0xFF01 && r <= 0xFF5E:
			b.WriteRune(r - 0xFEE0)
		case r == 0x3000:
			b.WriteRune(' ')
		default:
			b.WriteRune(r)
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

// Check returns whether the text should be blocked, and which rules fired.
func Check(text string) Verdict {
	if utf8.RuneCountInString(text) > MaxChars {
		return Verdict{true, []string{"too-long"}}
	}
	clean := Normalise(text)
	var reasons []string
	for _, r := range rules {
		if r.re.MatchString(clean) {
			reasons = append(reasons, r.name)
		}
	}
	return Verdict{len(reasons) > 0, reasons}
}
