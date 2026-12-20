package smt

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"os/exec"
	"strconv"
	"strings"

	"github.com/ts-contracts/plugin/predicate"
)

// Status is the outcome of a proof obligation.
type Status int

const (
	Proved Status = iota
	Disproved
	Unknown
)

// Decl declares a free constant.
type Decl struct {
	Name string
	Sort Sort
}

// Observed is a term whose value the counterexample reports.
type Observed struct {
	Label string
	Term  Term
}

// Query asks whether Hyps imply Goal. The solver searches for a model of
// Hyps and not(Goal); such a model is a counterexample.
type Query struct {
	Decls   []Decl
	Hyps    []Term
	Goal    Term
	Observe []Observed
}

// Value is one entry of a counterexample.
type Value struct {
	Label string
	Text  string
}

// Result is the answer for one Query.
type Result struct {
	Status Status
	Model  []Value
	Reason string // why the solver answered unknown
}

// Solver runs z3 as a child process, one process per query, with a
// deterministic resource limit (rlimit) instead of a wall-clock timeout.
type Solver struct {
	Path   string
	Rlimit uint64
}

// Script renders the SMT-LIB2 script for q.
func (s *Solver) Script(q Query) string {
	var b strings.Builder
	b.WriteString("(set-option :produce-models true)\n")
	fmt.Fprintf(&b, "(set-option :rlimit %d)\n", s.Rlimit)
	for _, d := range q.Decls {
		fmt.Fprintf(&b, "(declare-const %s %s)\n", d.Name, d.Sort.SMT())
	}
	for _, h := range q.Hyps {
		fmt.Fprintf(&b, "(assert %s)\n", h.S)
	}
	fmt.Fprintf(&b, "(assert (not %s))\n", q.Goal.S)
	b.WriteString("(check-sat)\n(get-info :reason-unknown)\n")
	if len(q.Observe) > 0 {
		b.WriteString("(get-value (")
		for i, o := range q.Observe {
			if i > 0 {
				b.WriteByte(' ')
			}
			b.WriteString(o.Term.S)
		}
		b.WriteString("))\n")
	}
	return b.String()
}

// ErrSolverUnavailable reports that the z3 binary could not be started.
var ErrSolverUnavailable = errors.New("z3 solver unavailable")

// Check decides q.
func (s *Solver) Check(q Query) (Result, error) {
	cmd := exec.Command(s.Path, "-in", "-smt2")
	cmd.Stdin = strings.NewReader(s.Script(q))
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	runErr := cmd.Run()
	var execErr *exec.Error
	if errors.As(runErr, &execErr) {
		return Result{}, fmt.Errorf("%w: %v", ErrSolverUnavailable, runErr)
	}
	return parseOutput(out.String(), q)
}

func parseOutput(out string, q Query) (Result, error) {
	exprs, err := parseSexprs(out)
	if err != nil || len(exprs) == 0 {
		return Result{}, fmt.Errorf("z3: unreadable output %q", out)
	}
	head := exprs[0].atom
	reason := ""
	if len(exprs) > 1 && len(exprs[1].list) == 2 {
		reason = strings.Trim(exprs[1].list[1].atom, `"`)
	}
	switch head {
	case "unsat":
		return Result{Status: Proved}, nil
	case "unknown":
		if reason == "" {
			reason = "unknown"
		}
		if strings.Contains(reason, "max. resource limit") || strings.Contains(reason, "canceled") {
			reason = "resource limit (rlimit) exhausted"
		}
		return Result{Status: Unknown, Reason: reason}, nil
	case "sat":
		res := Result{Status: Disproved}
		if len(exprs) > 2 && len(q.Observe) > 0 {
			pairs := exprs[2].list
			for i, o := range q.Observe {
				if i >= len(pairs) || len(pairs[i].list) != 2 {
					break
				}
				res.Model = append(res.Model, Value{Label: o.Label, Text: RenderValue(pairs[i].list[1])})
			}
		}
		return res, nil
	}
	return Result{}, fmt.Errorf("z3: unexpected answer %q (output %q)", head, out)
}

// sexpr is a parsed S-expression.
type sexpr struct {
	atom string
	list []sexpr
	isList bool
}

func parseSexprs(s string) ([]sexpr, error) {
	var out []sexpr
	i := 0
	for {
		for i < len(s) && (s[i] == ' ' || s[i] == '\n' || s[i] == '\t' || s[i] == '\r') {
			i++
		}
		if i >= len(s) {
			return out, nil
		}
		e, n, err := parseSexpr(s, i)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
		i = n
	}
}

func parseSexpr(s string, i int) (sexpr, int, error) {
	if s[i] == '(' {
		i++
		var items []sexpr
		for {
			for i < len(s) && (s[i] == ' ' || s[i] == '\n' || s[i] == '\t' || s[i] == '\r') {
				i++
			}
			if i >= len(s) {
				return sexpr{}, i, errors.New("unbalanced")
			}
			if s[i] == ')' {
				return sexpr{list: items, isList: true}, i + 1, nil
			}
			e, n, err := parseSexpr(s, i)
			if err != nil {
				return sexpr{}, n, err
			}
			items = append(items, e)
			i = n
		}
	}
	if s[i] == '"' {
		j := i + 1
		for j < len(s) {
			if s[j] == '"' {
				if j+1 < len(s) && s[j+1] == '"' {
					j += 2
					continue
				}
				return sexpr{atom: s[i : j+1]}, j + 1, nil
			}
			j++
		}
		return sexpr{}, j, errors.New("unterminated string")
	}
	j := i
	for j < len(s) && s[j] != ' ' && s[j] != '\n' && s[j] != '\t' && s[j] != '\r' && s[j] != '(' && s[j] != ')' {
		j++
	}
	return sexpr{atom: s[i:j]}, j, nil
}

// RenderValue renders a model value as JavaScript source text.
func RenderValue(e sexpr) string {
	if !e.isList {
		switch {
		case strings.HasPrefix(e.atom, `"`):
			return strconv.Quote(decodeSMTString(e.atom))
		case e.atom == "true" || e.atom == "false":
			return e.atom
		}
		return e.atom
	}
	if f, ok := fpValue(e); ok {
		return predicate.FormatNumber(f)
	}
	return "?"
}

// FloatValue converts a z3 floating-point model value to float64.
func fpValue(e sexpr) (float64, bool) {
	l := e.list
	if len(l) == 4 && l[0].atom == "_" {
		switch l[1].atom {
		case "+zero":
			return 0, true
		case "-zero":
			return math.Copysign(0, -1), true
		case "+oo":
			return math.Inf(1), true
		case "-oo":
			return math.Inf(-1), true
		case "NaN":
			return math.NaN(), true
		}
	}
	if len(l) == 4 && l[0].atom == "fp" {
		sign, ok1 := bitsOf(l[1].atom)
		exp, ok2 := bitsOf(l[2].atom)
		mant, ok3 := bitsOf(l[3].atom)
		if ok1 && ok2 && ok3 {
			return math.Float64frombits(sign<<63 | exp<<52 | mant), true
		}
	}
	return 0, false
}

func bitsOf(lit string) (uint64, bool) {
	var v uint64
	var err error
	switch {
	case strings.HasPrefix(lit, "#b"):
		v, err = strconv.ParseUint(lit[2:], 2, 64)
	case strings.HasPrefix(lit, "#x"):
		v, err = strconv.ParseUint(lit[2:], 16, 64)
	default:
		return 0, false
	}
	return v, err == nil
}

func decodeSMTString(lit string) string {
	body := strings.ReplaceAll(lit[1:len(lit)-1], `""`, `"`)
	var b strings.Builder
	for i := 0; i < len(body); i++ {
		if strings.HasPrefix(body[i:], `\u{`) {
			end := strings.IndexByte(body[i:], '}')
			if end > 0 {
				if r, err := strconv.ParseUint(body[i+3:i+end], 16, 32); err == nil {
					b.WriteRune(rune(r))
					i += end
					continue
				}
			}
		}
		b.WriteByte(body[i])
	}
	return b.String()
}
