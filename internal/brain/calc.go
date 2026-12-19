package brain

import (
	"errors"
	"math"
	"strconv"
	"strings"
)

// SafeEval evaluates plain arithmetic only: numbers, + - * / // % ** and brackets.
// Anything else returns an error. It is a small hand-written parser, not eval.
func SafeEval(expr string) (float64, error) {
	if len(expr) > 100 {
		return 0, errors.New("expression too long")
	}
	p := &parser{s: strings.TrimSpace(expr)}
	v, err := p.expr()
	if err != nil {
		return 0, err
	}
	p.skip()
	if p.i != len(p.s) {
		return 0, errors.New("not arithmetic")
	}
	if math.IsInf(v, 0) || math.IsNaN(v) {
		return 0, errors.New("result too large")
	}
	return v, nil
}

type parser struct {
	s string
	i int
}

func (p *parser) skip() {
	for p.i < len(p.s) && p.s[p.i] == ' ' {
		p.i++
	}
}

func (p *parser) accept(op string) bool {
	p.skip()
	if strings.HasPrefix(p.s[p.i:], op) {
		p.i += len(op)
		return true
	}
	return false
}

// next reports which of the operators comes next, without consuming it.
func (p *parser) peek(ops ...string) string {
	p.skip()
	for _, op := range ops {
		if strings.HasPrefix(p.s[p.i:], op) {
			return op
		}
	}
	return ""
}

func (p *parser) expr() (float64, error) {
	left, err := p.term()
	if err != nil {
		return 0, err
	}
	for {
		op := p.peek("+", "-")
		if op == "" {
			return left, nil
		}
		p.accept(op)
		right, err := p.term()
		if err != nil {
			return 0, err
		}
		if op == "+" {
			left += right
		} else {
			left -= right
		}
	}
}

func (p *parser) term() (float64, error) {
	left, err := p.unary()
	if err != nil {
		return 0, err
	}
	for {
		// "**" must not be read as two "*".
		if strings.HasPrefix(strings.TrimLeft(p.s[p.i:], " "), "**") {
			return left, nil
		}
		op := p.peek("//", "*", "/", "%")
		if op == "" {
			return left, nil
		}
		p.accept(op)
		right, err := p.unary()
		if err != nil {
			return 0, err
		}
		if (op == "/" || op == "//" || op == "%") && right == 0 {
			return 0, errors.New("division by zero")
		}
		switch op {
		case "*":
			left *= right
		case "/":
			left /= right
		case "//":
			left = math.Floor(left / right)
		case "%":
			left = left - right*math.Floor(left/right)
		}
	}
}

func (p *parser) unary() (float64, error) {
	if p.accept("-") {
		v, err := p.unary()
		return -v, err
	}
	if p.accept("+") {
		return p.unary()
	}
	return p.power()
}

func (p *parser) power() (float64, error) {
	base, err := p.atom()
	if err != nil {
		return 0, err
	}
	if p.accept("**") {
		exp, err := p.unary()
		if err != nil {
			return 0, err
		}
		if math.Abs(exp) > 100 || math.Abs(base) > 1e6 {
			return 0, errors.New("power too large")
		}
		return math.Pow(base, exp), nil
	}
	return base, nil
}

func (p *parser) atom() (float64, error) {
	p.skip()
	if p.accept("(") {
		v, err := p.expr()
		if err != nil {
			return 0, err
		}
		if !p.accept(")") {
			return 0, errors.New("not arithmetic")
		}
		return v, nil
	}
	start := p.i
	for p.i < len(p.s) && (p.s[p.i] >= '0' && p.s[p.i] <= '9' || p.s[p.i] == '.') {
		p.i++
	}
	if start == p.i {
		return 0, errors.New("not arithmetic")
	}
	v, err := strconv.ParseFloat(p.s[start:p.i], 64)
	if err != nil {
		return 0, errors.New("not arithmetic")
	}
	return v, nil
}

// FormatNumber prints whole numbers without a decimal point and others with up to 6 digits.
func FormatNumber(v float64) string {
	if v == math.Trunc(v) && math.Abs(v) < 1e15 {
		return strconv.FormatInt(int64(v), 10)
	}
	return strconv.FormatFloat(v, 'g', 6, 64)
}
