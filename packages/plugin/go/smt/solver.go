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
type Declaration struct {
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
	Declarations []Declaration
	Hypotheses   []Term
	Goal         Term
	Observe      []Observed
}

// Value is one entry of a counterexample.
type Value struct {
	Label string
	Text  string
}

// Result is the answer for one Query.
type Result struct {
	Reason string
	Model  []Value
	Status Status
}

// Solver runs z3 as a child process, one process per query, with a
// deterministic resource limit (rlimit) instead of a wall-clock timeout.
type Solver struct {
	Path   string
	Rlimit uint64
}

// Script renders the SMT-LIB2 script for q.
func (solver *Solver) Script(query Query) string {
	var builder strings.Builder
	builder.WriteString("(set-option :produce-models true)\n")
	fmt.Fprintf(&builder, "(set-option :rlimit %d)\n", solver.Rlimit)

	for _, declaration := range query.Declarations {
		fmt.Fprintf(&builder, "(declare-const %s %s)\n", declaration.Name, declaration.Sort.SMT())
	}

	for _, helper := range query.Hypotheses {
		fmt.Fprintf(&builder, "(assert %s)\n", helper.Text)
	}

	fmt.Fprintf(&builder, "(assert (not %s))\n", query.Goal.Text)
	builder.WriteString("(check-sat)\n(get-info :reason-unknown)\n")

	if len(query.Observe) > 0 {
		builder.WriteString("(get-value (")

		for index, observed := range query.Observe {
			if index > 0 {
				builder.WriteByte(' ')
			}

			builder.WriteString(observed.Term.Text)
		}

		builder.WriteString("))\n")
	}

	return builder.String()
}

// ErrSolverUnavailable reports that the z3 binary could not be started.
var ErrSolverUnavailable = errors.New("z3 solver unavailable")

// Check decides q.
func (solver *Solver) Check(query Query) (Result, error) {
	command := exec.Command(solver.Path, "-in", "-smt2")
	command.Stdin = strings.NewReader(solver.Script(query))

	var out, errorOutput bytes.Buffer

	command.Stdout, command.Stderr = &out, &errorOutput
	runError := command.Run()

	if _, ok := errors.AsType[*exec.Error](runError); ok {
		return Result{}, fmt.Errorf("%w: %w", ErrSolverUnavailable, runError)
	}

	return parseOutput(out.String(), query)
}

func parseOutput(out string, query Query) (Result, error) {
	expressions, parseOutputError := parseSymbolicExpressions(out)
	if parseOutputError != nil || len(expressions) == 0 {
		return Result{}, fmt.Errorf("z3: unreadable output %q", out)
	}

	head := expressions[0].atom

	reason := ""
	if len(expressions) > 1 && len(expressions[1].list) == 2 {
		reason = strings.Trim(expressions[1].list[1].atom, `"`)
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
		result := Result{Status: Disproved}

		if len(expressions) > 2 && len(query.Observe) > 0 {
			pairs := expressions[2].list
			for index, observed := range query.Observe {
				if index >= len(pairs) || len(pairs[index].list) != 2 {
					break
				}

				result.Model = append(
					result.Model,
					Value{Label: observed.Label, Text: RenderValue(pairs[index].list[1])},
				)
			}
		}

		return result, nil
	}

	return Result{}, fmt.Errorf("z3: unexpected answer %q (output %q)", head, out)
}

// sexpr is a parsed S-expression.
type symbolicExpression struct {
	atom   string
	list   []symbolicExpression
	isList bool
}

func parseSymbolicExpressions(text string) ([]symbolicExpression, error) {
	var out []symbolicExpression

	index := 0
	for {
		for index < len(text) && (text[index] == ' ' || text[index] == '\n' || text[index] == '\t' || text[index] == '\r') {
			index++
		}

		if index >= len(text) {
			return out, nil
		}

		parsed, count, parseSexprsError := parseSymbolicExpression(text, index)
		if parseSexprsError != nil {
			return nil, parseSexprsError
		}

		out = append(out, parsed)
		index = count
	}
}

func parseSymbolicExpression(text string, index int) (symbolicExpression, int, error) {
	if text[index] == '(' {
		index++

		var items []symbolicExpression

		for {
			for index < len(text) && (text[index] == ' ' || text[index] == '\n' || text[index] == '\t' || text[index] == '\r') {
				index++
			}

			if index >= len(text) {
				return symbolicExpression{}, index, errors.New("unbalanced")
			}

			if text[index] == ')' {
				return symbolicExpression{list: items, isList: true}, index + 1, nil
			}

			parsed, count, parseSexprError := parseSymbolicExpression(text, index)
			if parseSexprError != nil {
				return symbolicExpression{}, count, parseSexprError
			}

			items = append(items, parsed)
			index = count
		}
	}

	if text[index] == '"' {
		innerIndex := index + 1
		for innerIndex < len(text) {
			if text[innerIndex] == '"' {
				if innerIndex+1 < len(text) && text[innerIndex+1] == '"' {
					innerIndex += 2

					continue
				}

				return symbolicExpression{atom: text[index : innerIndex+1]}, innerIndex + 1, nil
			}

			innerIndex++
		}

		return symbolicExpression{}, innerIndex, errors.New("unterminated string")
	}

	innerIndex := index
	for innerIndex < len(text) && text[innerIndex] != ' ' && text[innerIndex] != '\n' && text[innerIndex] != '\t' && text[innerIndex] != '\r' && text[innerIndex] != '(' && text[innerIndex] != ')' {
		innerIndex++
	}

	return symbolicExpression{atom: text[index:innerIndex]}, innerIndex, nil
}

// RenderValue renders a model value as JavaScript source text.
func RenderValue(parsed symbolicExpression) string {
	if !parsed.isList {
		switch {
		case strings.HasPrefix(parsed.atom, `"`):
			return strconv.Quote(decodeSMTString(parsed.atom))
		case parsed.atom == "true" || parsed.atom == "false":
			return parsed.atom
		}

		return parsed.atom
	}

	if number, found := floatingPointValue(parsed); found {
		return predicate.FormatNumber(number)
	}

	return "?"
}

// FloatValue converts a z3 floating-point model value to float64.
func floatingPointValue(parsed symbolicExpression) (float64, bool) {
	left := parsed.list
	if len(left) == 4 && left[0].atom == "_" {
		switch left[1].atom {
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

	if len(left) == 4 && left[0].atom == "fp" {
		sign, signFound := bitsOf(left[1].atom)
		exponent, exponentFound := bitsOf(left[2].atom)

		mantissa, mantissaFound := bitsOf(left[3].atom)
		if signFound && exponentFound && mantissaFound {
			return math.Float64frombits(sign<<63 | exponent<<52 | mantissa), true
		}
	}

	return 0, false
}

func bitsOf(literal string) (uint64, bool) {
	var (
		bits        uint64
		bitsOfError error
	)

	switch {
	case strings.HasPrefix(literal, "#b"):
		bits, bitsOfError = strconv.ParseUint(literal[2:], 2, 64)
	case strings.HasPrefix(literal, "#x"):
		bits, bitsOfError = strconv.ParseUint(literal[2:], 16, 64)
	default:
		return 0, false
	}

	return bits, bitsOfError == nil
}

func decodeSMTString(literal string) string {
	body := strings.ReplaceAll(literal[1:len(literal)-1], `""`, `"`)

	var builder strings.Builder

	for index := 0; index < len(body); index++ {
		if strings.HasPrefix(body[index:], `\u{`) {
			end := strings.IndexByte(body[index:], '}')
			if end > 0 {
				if right, decodeSMTStringError := strconv.ParseUint(
					body[index+3:index+end],
					16,
					32,
				); decodeSMTStringError == nil {
					builder.WriteRune(rune(right))

					index += end

					continue
				}
			}
		}

		builder.WriteByte(body[index])
	}

	return builder.String()
}
