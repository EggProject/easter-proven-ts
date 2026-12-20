// Package predicate parses contract conditions written in the contract type
// library (for example "Number.isInteger(n) && n > 0") with a whitelisted
// grammar. The parsed AST is the single source for both the SMT encoding and
// the generated runtime check. Predicate text is never copied into emitted
// JavaScript: anything outside the grammar is a parse error.
//
// Grammar (precedence from low to high):
//
//	or      := and ("||" and)*
//	and     := not ("&&" not)*
//	not     := "!" not | compare
//	compare := additive (("<" | "<=" | ">" | ">=" | "===" | "!==") additive)?
//	additive:= mult (("+" | "-") mult)*
//	mult    := unary (("*" | "/") unary)*
//	unary   := "-" unary | primary
//	primary := NUMBER | "true" | "false" | BINDER | BINDER ".length"
//	         | ("Number.isInteger" | "Number.isFinite") "(" or ")"
//	         | "(" or ")"
//
// BINDER is "n" for number contracts and "s" for string contracts.
package predicate

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Base is the runtime base type of a contract.
type Base int

const (
	BaseNumber Base = iota
	BaseString
)

func (b Base) String() string {
	if b == BaseString {
		return "string"
	}
	return "number"
}

// Binder returns the only identifier a predicate over this base may use.
func (b Base) Binder() string {
	if b == BaseString {
		return "s"
	}
	return "n"
}

// Sort is the static type of a predicate subexpression.
type Sort int

const (
	SortNumber Sort = iota
	SortBool
	SortString
)

// Op enumerates the whitelisted operators and calls.
type Op string

const (
	OpOr        Op = "||"
	OpAnd       Op = "&&"
	OpNot       Op = "!"
	OpLt        Op = "<"
	OpLe        Op = "<="
	OpGt        Op = ">"
	OpGe        Op = ">="
	OpEq        Op = "==="
	OpNe        Op = "!=="
	OpAdd       Op = "+"
	OpSub       Op = "-"
	OpMul       Op = "*"
	OpDiv       Op = "/"
	OpNeg       Op = "neg"
	OpIsInteger Op = "Number.isInteger"
	OpIsFinite  Op = "Number.isFinite"
	OpLength    Op = "length"
)

// Expr is a node of the predicate AST.
type Expr struct {
	Kind  ExprKind
	Op    Op
	Num   float64 // KindNumber
	Bool  bool    // KindBool
	Args  []*Expr
	Sort  Sort
	Token string // source spelling of a number literal, for messages
}

// ExprKind discriminates Expr.
type ExprKind int

const (
	KindNumber ExprKind = iota
	KindBool
	KindBinder
	KindApply
)

// Predicate is a parsed, type-checked contract condition.
type Predicate struct {
	Base   Base
	Source string
	Root   *Expr
}

// Parse parses and type-checks src as a condition over base. The result is
// always boolean-sorted.
func Parse(src string, base Base) (*Predicate, error) {
	toks, err := lex(src)
	if err != nil {
		return nil, err
	}
	p := &parser{toks: toks, base: base}
	e, err := p.or()
	if err != nil {
		return nil, err
	}
	if p.peek().kind != tEOF {
		return nil, fmt.Errorf("unexpected %q at offset %d", p.peek().text, p.peek().pos)
	}
	if e.Sort != SortBool {
		return nil, fmt.Errorf("condition must be boolean")
	}
	return &Predicate{Base: base, Source: src, Root: e}, nil
}

type tokKind int

const (
	tEOF tokKind = iota
	tNum
	tIdent
	tOp
)

type token struct {
	kind tokKind
	text string
	pos  int
}

var operators = []string{"===", "!==", "<=", ">=", "&&", "||", "<", ">", "!", "+", "-", "*", "/", "(", ")", "."}

func lex(src string) ([]token, error) {
	var out []token
	i := 0
	for i < len(src) {
		c := src[i]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			i++
		case c >= '0' && c <= '9':
			j := i
			for j < len(src) && (src[j] >= '0' && src[j] <= '9' || src[j] == '.') {
				j++
			}
			out = append(out, token{tNum, src[i:j], i})
			i = j
		case c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_':
			j := i
			for j < len(src) && (src[j] >= 'a' && src[j] <= 'z' || src[j] >= 'A' && src[j] <= 'Z' || src[j] >= '0' && src[j] <= '9' || src[j] == '_') {
				j++
			}
			out = append(out, token{tIdent, src[i:j], i})
			i = j
		default:
			matched := false
			for _, op := range operators {
				if strings.HasPrefix(src[i:], op) {
					out = append(out, token{tOp, op, i})
					i += len(op)
					matched = true
					break
				}
			}
			if !matched {
				return nil, fmt.Errorf("character %q at offset %d is not allowed in a contract condition", c, i)
			}
		}
	}
	return append(out, token{tEOF, "", len(src)}), nil
}

type parser struct {
	toks []token
	i    int
	base Base
}

func (p *parser) peek() token { return p.toks[p.i] }
func (p *parser) next() token  { t := p.toks[p.i]; p.i++; return t }
func (p *parser) isOp(s string) bool {
	t := p.peek()
	return t.kind == tOp && t.text == s
}
func (p *parser) expectOp(s string) error {
	if !p.isOp(s) {
		return fmt.Errorf("expected %q at offset %d, found %q", s, p.peek().pos, p.peek().text)
	}
	p.i++
	return nil
}

func apply(op Op, sort Sort, args ...*Expr) *Expr {
	return &Expr{Kind: KindApply, Op: op, Sort: sort, Args: args}
}

func want(e *Expr, s Sort, what string) error {
	if e.Sort != s {
		return fmt.Errorf("%s expects a %s operand", what, sortName(s))
	}
	return nil
}

func sortName(s Sort) string {
	switch s {
	case SortBool:
		return "boolean"
	case SortString:
		return "string"
	}
	return "number"
}

func (p *parser) or() (*Expr, error) {
	l, err := p.and()
	if err != nil {
		return nil, err
	}
	for p.isOp("||") {
		p.next()
		r, err := p.and()
		if err != nil {
			return nil, err
		}
		if err := want(l, SortBool, "||"); err != nil {
			return nil, err
		}
		if err := want(r, SortBool, "||"); err != nil {
			return nil, err
		}
		l = apply(OpOr, SortBool, l, r)
	}
	return l, nil
}

func (p *parser) and() (*Expr, error) {
	l, err := p.not()
	if err != nil {
		return nil, err
	}
	for p.isOp("&&") {
		p.next()
		r, err := p.not()
		if err != nil {
			return nil, err
		}
		if err := want(l, SortBool, "&&"); err != nil {
			return nil, err
		}
		if err := want(r, SortBool, "&&"); err != nil {
			return nil, err
		}
		l = apply(OpAnd, SortBool, l, r)
	}
	return l, nil
}

func (p *parser) not() (*Expr, error) {
	if p.isOp("!") {
		p.next()
		e, err := p.not()
		if err != nil {
			return nil, err
		}
		if err := want(e, SortBool, "!"); err != nil {
			return nil, err
		}
		return apply(OpNot, SortBool, e), nil
	}
	return p.compare()
}

func (p *parser) compare() (*Expr, error) {
	l, err := p.additive()
	if err != nil {
		return nil, err
	}
	for _, op := range []Op{OpEq, OpNe, OpLe, OpGe, OpLt, OpGt} {
		if p.isOp(string(op)) {
			p.next()
			r, err := p.additive()
			if err != nil {
				return nil, err
			}
			if err := want(l, SortNumber, string(op)); err != nil {
				return nil, err
			}
			if err := want(r, SortNumber, string(op)); err != nil {
				return nil, err
			}
			return apply(op, SortBool, l, r), nil
		}
	}
	return l, nil
}

func (p *parser) additive() (*Expr, error) {
	l, err := p.mult()
	if err != nil {
		return nil, err
	}
	for p.isOp("+") || p.isOp("-") {
		op := Op(p.next().text)
		r, err := p.mult()
		if err != nil {
			return nil, err
		}
		if err := want(l, SortNumber, string(op)); err != nil {
			return nil, err
		}
		if err := want(r, SortNumber, string(op)); err != nil {
			return nil, err
		}
		l = apply(op, SortNumber, l, r)
	}
	return l, nil
}

func (p *parser) mult() (*Expr, error) {
	l, err := p.unary()
	if err != nil {
		return nil, err
	}
	for p.isOp("*") || p.isOp("/") {
		op := Op(p.next().text)
		r, err := p.unary()
		if err != nil {
			return nil, err
		}
		if err := want(l, SortNumber, string(op)); err != nil {
			return nil, err
		}
		if err := want(r, SortNumber, string(op)); err != nil {
			return nil, err
		}
		l = apply(op, SortNumber, l, r)
	}
	return l, nil
}

func (p *parser) unary() (*Expr, error) {
	if p.isOp("-") {
		p.next()
		e, err := p.unary()
		if err != nil {
			return nil, err
		}
		if err := want(e, SortNumber, "unary -"); err != nil {
			return nil, err
		}
		return apply(OpNeg, SortNumber, e), nil
	}
	return p.primary()
}

func (p *parser) primary() (*Expr, error) {
	t := p.next()
	switch t.kind {
	case tNum:
		if strings.Count(t.text, ".") > 1 || strings.HasSuffix(t.text, ".") {
			return nil, fmt.Errorf("malformed number %q", t.text)
		}
		v, err := strconv.ParseFloat(t.text, 64)
		if err != nil || math.IsInf(v, 0) {
			return nil, fmt.Errorf("malformed number %q", t.text)
		}
		return &Expr{Kind: KindNumber, Num: v, Sort: SortNumber, Token: t.text}, nil
	case tIdent:
		switch t.text {
		case "true", "false":
			return &Expr{Kind: KindBool, Bool: t.text == "true", Sort: SortBool}, nil
		case "Number":
			if err := p.expectOp("."); err != nil {
				return nil, err
			}
			fn := p.next()
			var op Op
			switch fn.text {
			case "isInteger":
				op = OpIsInteger
			case "isFinite":
				op = OpIsFinite
			default:
				return nil, fmt.Errorf("Number.%s is not allowed in a contract condition", fn.text)
			}
			if err := p.expectOp("("); err != nil {
				return nil, err
			}
			arg, err := p.or()
			if err != nil {
				return nil, err
			}
			if err := p.expectOp(")"); err != nil {
				return nil, err
			}
			if err := want(arg, SortNumber, string(op)); err != nil {
				return nil, err
			}
			return apply(op, SortBool, arg), nil
		case p.base.Binder():
			binder := &Expr{Kind: KindBinder, Sort: SortNumber}
			if p.base == BaseString {
				binder.Sort = SortString
			}
			if p.isOp(".") {
				p.next()
				prop := p.next()
				if prop.text != "length" || p.base != BaseString {
					return nil, fmt.Errorf("property %q is not allowed in a contract condition", prop.text)
				}
				return apply(OpLength, SortNumber, binder), nil
			}
			if binder.Sort == SortString {
				return nil, fmt.Errorf("a string binder may only be used as %s.length", p.base.Binder())
			}
			return binder, nil
		default:
			return nil, fmt.Errorf("identifier %q is not allowed in a contract condition (only %q)", t.text, p.base.Binder())
		}
	case tOp:
		if t.text == "(" {
			e, err := p.or()
			if err != nil {
				return nil, err
			}
			if err := p.expectOp(")"); err != nil {
				return nil, err
			}
			return e, nil
		}
	}
	if t.kind == tEOF {
		return nil, fmt.Errorf("unexpected end of condition")
	}
	return nil, fmt.Errorf("unexpected %q at offset %d", t.text, t.pos)
}
