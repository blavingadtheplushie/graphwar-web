package game

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode"
)

// Expression is a safe, parsed mathematical expression. No code is evaluated.
type Expression interface {
	Eval(x, y, v float64) float64
}

type tokenKind int

const (
	tokenEOF tokenKind = iota
	tokenNumber
	tokenIdent
	tokenOperator
	tokenLeft
	tokenRight
	tokenComma
)

type token struct {
	kind tokenKind
	text string
	num  float64
}

type parser struct {
	tokens []token
	pos    int
	depth  int
}

type numberExpr float64

func (n numberExpr) Eval(_, _, _ float64) float64 { return float64(n) }

type variableExpr byte

func (n variableExpr) Eval(x, y, v float64) float64 {
	switch n {
	case 'x':
		return x
	case 'y':
		return y
	default:
		return v
	}
}

type unaryExpr struct {
	op    byte
	value Expression
}

func (n unaryExpr) Eval(x, y, v float64) float64 {
	value := n.value.Eval(x, y, v)
	if n.op == '-' {
		return -value
	}
	return value
}

type binaryExpr struct {
	op          byte
	left, right Expression
}

func (n binaryExpr) Eval(x, y, v float64) float64 {
	a, b := n.left.Eval(x, y, v), n.right.Eval(x, y, v)
	switch n.op {
	case '+':
		return a + b
	case '-':
		return a - b
	case '*':
		return a * b
	case '/':
		return a / b
	case '^':
		return math.Pow(a, b)
	}
	return math.NaN()
}

type functionExpr struct {
	name string
	args []Expression
}

func (n functionExpr) Eval(x, y, v float64) float64 {
	a := n.args[0].Eval(x, y, v)
	switch n.name {
	case "sin":
		return math.Sin(a)
	case "cos":
		return math.Cos(a)
	case "tan":
		return math.Tan(a)
	case "asin":
		return math.Asin(a)
	case "acos":
		return math.Acos(a)
	case "atan":
		return math.Atan(a)
	case "sqrt":
		return math.Sqrt(a)
	case "abs":
		return math.Abs(a)
	case "ln":
		return math.Log(a)
	case "log":
		return math.Log10(a)
	case "exp":
		return math.Exp(a)
	case "floor":
		return math.Floor(a)
	case "ceil":
		return math.Ceil(a)
	case "min":
		return math.Min(a, n.args[1].Eval(x, y, v))
	case "max":
		return math.Max(a, n.args[1].Eval(x, y, v))
	}
	return math.NaN()
}

// ParseExpression parses the infix syntax used by all three game modes.
func ParseExpression(input string) (Expression, error) {
	input = strings.TrimSpace(strings.ToLower(input))
	input = strings.TrimSpace(strings.TrimPrefix(input, "y="))
	if input == "" {
		return nil, fmt.Errorf("enter a function first")
	}
	if len(input) > 180 {
		return nil, fmt.Errorf("function is too long (180 characters max)")
	}
	tokens, err := lex(input)
	if err != nil {
		return nil, err
	}
	if len(tokens) > 256 {
		return nil, fmt.Errorf("function is too complex")
	}
	p := &parser{tokens: tokens}
	expr, err := p.parseAdd()
	if err != nil {
		return nil, err
	}
	if p.peek().kind != tokenEOF {
		return nil, fmt.Errorf("unexpected %q near position %d", p.peek().text, p.pos+1)
	}
	return expr, nil
}

func lex(input string) ([]token, error) {
	var out []token
	for i := 0; i < len(input); {
		r := rune(input[i])
		if unicode.IsSpace(r) {
			i++
			continue
		}
		if strings.ContainsRune("+-*/^", r) {
			out = append(out, token{kind: tokenOperator, text: string(r)})
			i++
			continue
		}
		if r == '(' {
			out = append(out, token{kind: tokenLeft, text: "("})
			i++
			continue
		}
		if r == ')' {
			out = append(out, token{kind: tokenRight, text: ")"})
			i++
			continue
		}
		if r == ',' {
			out = append(out, token{kind: tokenComma, text: ","})
			i++
			continue
		}
		if (r >= '0' && r <= '9') || r == '.' {
			start := i
			dots := 0
			for i < len(input) && ((input[i] >= '0' && input[i] <= '9') || input[i] == '.') {
				if input[i] == '.' {
					dots++
				}
				i++
			}
			if dots > 1 {
				return nil, fmt.Errorf("invalid number %q", input[start:i])
			}
			// Scientific notation is accepted without confusing e with Euler's constant.
			if i < len(input) && input[i] == 'e' {
				j := i + 1
				if j < len(input) && (input[j] == '+' || input[j] == '-') {
					j++
				}
				digit := j
				for j < len(input) && input[j] >= '0' && input[j] <= '9' {
					j++
				}
				if j > digit {
					i = j
				}
			}
			n, err := strconv.ParseFloat(input[start:i], 64)
			if err != nil {
				return nil, fmt.Errorf("invalid number %q", input[start:i])
			}
			out = append(out, token{kind: tokenNumber, text: input[start:i], num: n})
			continue
		}
		if unicode.IsLetter(r) {
			start := i
			for i < len(input) && unicode.IsLetter(rune(input[i])) {
				i++
			}
			out = append(out, token{kind: tokenIdent, text: input[start:i]})
			continue
		}
		return nil, fmt.Errorf("unsupported character %q", r)
	}
	out = append(out, token{kind: tokenEOF})
	return out, nil
}

func (p *parser) peek() token { return p.tokens[p.pos] }
func (p *parser) take() token {
	t := p.tokens[p.pos]
	if t.kind != tokenEOF {
		p.pos++
	}
	return t
}
func (p *parser) enter() error {
	p.depth++
	if p.depth > 64 {
		return fmt.Errorf("too many nested operations")
	}
	return nil
}
func (p *parser) leave() { p.depth-- }

func (p *parser) parseAdd() (Expression, error) {
	if err := p.enter(); err != nil {
		return nil, err
	}
	defer p.leave()
	left, err := p.parseMul()
	if err != nil {
		return nil, err
	}
	for p.peek().kind == tokenOperator && (p.peek().text == "+" || p.peek().text == "-") {
		op := p.take().text[0]
		right, err := p.parseMul()
		if err != nil {
			return nil, err
		}
		left = binaryExpr{op: op, left: left, right: right}
	}
	return left, nil
}

func startsImplicit(t token) bool {
	return t.kind == tokenNumber || t.kind == tokenIdent || t.kind == tokenLeft
}
func (p *parser) parseMul() (Expression, error) {
	left, err := p.parseUnary()
	if err != nil {
		return nil, err
	}
	for {
		if p.peek().kind == tokenOperator && (p.peek().text == "*" || p.peek().text == "/") {
			op := p.take().text[0]
			right, err := p.parseUnary()
			if err != nil {
				return nil, err
			}
			left = binaryExpr{op: op, left: left, right: right}
			continue
		}
		// Juxtaposition: 2x, 2(x+1), x sin(x).
		if startsImplicit(p.peek()) {
			right, err := p.parseUnary()
			if err != nil {
				return nil, err
			}
			left = binaryExpr{op: '*', left: left, right: right}
			continue
		}
		break
	}
	return left, nil
}

func (p *parser) parseUnary() (Expression, error) {
	if p.peek().kind == tokenOperator && (p.peek().text == "+" || p.peek().text == "-") {
		op := p.take().text[0]
		value, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		return unaryExpr{op: op, value: value}, nil
	}
	return p.parsePower()
}

func (p *parser) parsePower() (Expression, error) {
	left, err := p.parsePrimary()
	if err != nil {
		return nil, err
	}
	if p.peek().kind == tokenOperator && p.peek().text == "^" {
		p.take()
		right, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		return binaryExpr{op: '^', left: left, right: right}, nil
	}
	return left, nil
}

func (p *parser) parsePrimary() (Expression, error) {
	if err := p.enter(); err != nil {
		return nil, err
	}
	defer p.leave()
	t := p.take()
	switch t.kind {
	case tokenNumber:
		return numberExpr(t.num), nil
	case tokenLeft:
		expr, err := p.parseAdd()
		if err != nil {
			return nil, err
		}
		if p.peek().kind != tokenRight {
			return nil, fmt.Errorf("missing closing parenthesis")
		}
		p.take()
		return expr, nil
	case tokenIdent:
		switch t.text {
		case "x":
			return variableExpr('x'), nil
		case "y":
			return variableExpr('y'), nil
		case "v", "dy":
			return variableExpr('v'), nil
		case "pi":
			return numberExpr(math.Pi), nil
		case "e":
			return numberExpr(math.E), nil
		}
		switch t.text {
		case "sin", "cos", "tan", "asin", "acos", "atan", "sqrt", "abs", "ln", "log", "exp", "floor", "ceil", "min", "max":
		default:
			return nil, fmt.Errorf("unknown variable or function %q", t.text)
		}
		if p.peek().kind != tokenLeft {
			return nil, fmt.Errorf("%s needs parentheses", t.text)
		}
		p.take()
		first, err := p.parseAdd()
		if err != nil {
			return nil, err
		}
		args := []Expression{first}
		if t.text == "min" || t.text == "max" {
			if p.peek().kind != tokenComma {
				return nil, fmt.Errorf("%s needs two arguments", t.text)
			}
			p.take()
			second, err := p.parseAdd()
			if err != nil {
				return nil, err
			}
			args = append(args, second)
		}
		if p.peek().kind != tokenRight {
			return nil, fmt.Errorf("missing closing parenthesis after %s", t.text)
		}
		p.take()
		return functionExpr{name: t.text, args: args}, nil
	case tokenEOF:
		return nil, fmt.Errorf("function ends unexpectedly")
	}
	return nil, fmt.Errorf("unexpected %q", t.text)
}
