package smt

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"os/exec"
	"strconv"
	"strings"
	"unicode"

	"github.com/ts-contracts/plugin/predicate"
)

// Status is the outcome of a proof obligation.
type Status int

// The outcomes of a proof obligation.
const (
	Proved Status = iota
	Disproved
	Unknown
)

// Declaration declares a free constant.
type Declaration struct {
	Name string
	Sort Sort
}

// Observed is a term whose value the counterexample reports.
type Observed struct {
	Label string
	Term  Term
}

// Query asks whether Hypotheses imply Goal. The solver searches for a model
// of Hypotheses and not(Goal); such a model is a counterexample.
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

// UnavailableError reports that the z3 binary could not be started.
type UnavailableError struct {
	Cause error
}

func (unavailableError *UnavailableError) Error() string {
	return "z3 solver unavailable: " + unavailableError.Cause.Error()
}

func (unavailableError *UnavailableError) Unwrap() error { return unavailableError.Cause }

// OutputError reports output of z3 that is not an answer to the query.
type OutputError struct {
	Message string
}

func (outputError *OutputError) Error() string { return outputError.Message }

// Script renders the SMT-LIB2 script for query.
func (solver *Solver) Script(query *Query) string {
	var builder strings.Builder
	builder.WriteString("(set-option :produce-models true)\n")
	fmt.Fprintf(&builder, "(set-option :rlimit %d)\n", solver.Rlimit)

	for _, declaration := range query.Declarations {
		fmt.Fprintf(&builder, "(declare-const %s %s)\n", declaration.Name, declaration.Sort.SMT())
	}

	for _, hypothesis := range query.Hypotheses {
		fmt.Fprintf(&builder, "(assert %s)\n", hypothesis.Text)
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

// Check decides query.
func (solver *Solver) Check(query *Query) (Result, error) {
	output, runError := runScript(solver.Path, solver.Script(query))
	if runError != nil {
		return Result{Reason: "", Model: nil, Status: Unknown}, runError
	}

	return parseOutput(output, query)
}

// runScript runs the z3 binary at path on an SMT-LIB2 script given on stdin
// and returns its standard output. Only a failure to start z3 is an error:
// z3 reports problems with the script in its output.
func runScript(path, script string) (string, error) {
	// z3 is bounded by its deterministic rlimit, never by a deadline, so the
	// process has no cancellation context.
	command := exec.CommandContext(context.Background(), path, "-in", "-smt2")
	command.Stdin = strings.NewReader(script)

	var output, errorOutput bytes.Buffer

	command.Stdout, command.Stderr = &output, &errorOutput
	runError := command.Run()

	if startError, isStartError := errors.AsType[*exec.Error](runError); isStartError {
		return "", &UnavailableError{Cause: startError}
	}

	return output.String(), nil
}

func parseOutput(output string, query *Query) (Result, error) {
	expressions, parseError := parseSymbolicExpressions(output)
	if parseError != nil || len(expressions) == 0 {
		return unanswered(), &OutputError{Message: fmt.Sprintf("z3: unreadable output %q", output)}
	}

	head := expressions[0].atom

	reason := ""
	if len(expressions) > 1 && len(expressions[1].list) == 2 {
		reason = strings.Trim(expressions[1].list[1].atom, `"`)
	}

	switch head {
	case "unsat":
		return Result{Reason: "", Model: nil, Status: Proved}, nil
	case "unknown":
		return Result{Reason: unknownReason(reason), Model: nil, Status: Unknown}, nil
	case "sat":
		return Result{Reason: "", Model: counterexample(expressions, query), Status: Disproved}, nil
	}

	return unanswered(), &OutputError{Message: fmt.Sprintf("z3: unexpected answer %q (output %q)", head, output)}
}

func unanswered() Result { return Result{Reason: "", Model: nil, Status: Unknown} }

func unknownReason(reason string) string {
	if reason == "" {
		return "unknown"
	}

	if strings.Contains(reason, "max. resource limit") || strings.Contains(reason, "canceled") {
		return "resource limit (rlimit) exhausted"
	}

	return reason
}

// counterexample reads the observed values from the answer to get-value.
func counterexample(expressions []symbolicExpression, query *Query) []Value {
	if len(expressions) <= 2 || len(query.Observe) == 0 {
		return nil
	}

	var model []Value

	pairs := expressions[2].list
	for index, observed := range query.Observe {
		if index >= len(pairs) || len(pairs[index].list) != 2 {
			break
		}

		model = append(model, Value{Label: observed.Label, Text: renderValue(pairs[index].list[1])})
	}

	return model
}

// symbolicExpression is a parsed S-expression.
type symbolicExpression struct {
	atom   string
	list   []symbolicExpression
	isList bool
}

func atom(text string) symbolicExpression {
	return symbolicExpression{atom: text, list: nil, isList: false}
}

func isSeparator(character byte) bool {
	return character == ' ' || character == '\n' || character == '\t' || character == '\r'
}

func skipSeparators(text string, index int) int {
	for index < len(text) && isSeparator(text[index]) {
		index++
	}

	return index
}

func parseSymbolicExpressions(text string) ([]symbolicExpression, error) {
	var expressions []symbolicExpression

	index := 0
	for {
		index = skipSeparators(text, index)
		if index >= len(text) {
			return expressions, nil
		}

		parsed, end, parseError := parseSymbolicExpression(text, index)
		if parseError != nil {
			return nil, parseError
		}

		expressions = append(expressions, parsed)
		index = end
	}
}

func parseSymbolicExpression(text string, index int) (symbolicExpression, int, error) {
	switch text[index] {
	case '(':
		return parseList(text, index+1)
	case '"':
		return parseStringAtom(text, index)
	}

	end := index
	for end < len(text) && !isSeparator(text[end]) && text[end] != '(' && text[end] != ')' {
		end++
	}

	return atom(text[index:end]), end, nil
}

// parseList parses the items of a list that starts at index, after its "(".
func parseList(text string, index int) (symbolicExpression, int, error) {
	var items []symbolicExpression

	for {
		index = skipSeparators(text, index)
		if index >= len(text) {
			return atom(""), index, &OutputError{Message: "unbalanced"}
		}

		if text[index] == ')' {
			return symbolicExpression{atom: "", list: items, isList: true}, index + 1, nil
		}

		parsed, end, parseError := parseSymbolicExpression(text, index)
		if parseError != nil {
			return atom(""), end, parseError
		}

		items = append(items, parsed)
		index = end
	}
}

// parseStringAtom parses a string literal that starts at index; "" inside it
// is an escaped quote.
func parseStringAtom(text string, index int) (symbolicExpression, int, error) {
	end := index + 1
	for end < len(text) {
		if text[end] != '"' {
			end++

			continue
		}

		if end+1 < len(text) && text[end+1] == '"' {
			end += 2

			continue
		}

		return atom(text[index : end+1]), end + 1, nil
	}

	return atom(""), end, &OutputError{Message: "unterminated string"}
}

// renderValue renders a model value as JavaScript source text.
func renderValue(parsed symbolicExpression) string {
	if !parsed.isList {
		if strings.HasPrefix(parsed.atom, `"`) {
			return strconv.Quote(decodeSMTString(parsed.atom))
		}

		return parsed.atom
	}

	if number, found := floatingPointValue(parsed); found {
		return predicate.FormatNumber(number)
	}

	return "?"
}

// specialFloatingPointValues are the z3 spellings of the binary64 values
// without a bit pattern literal.
func specialFloatingPointValues() map[string]float64 {
	return map[string]float64{
		"+zero": 0,
		"-zero": math.Copysign(0, -1),
		"+oo":   math.Inf(1),
		"-oo":   math.Inf(-1),
		"NaN":   math.NaN(),
	}
}

// floatingPointValue converts a z3 floating-point model value to float64.
func floatingPointValue(parsed symbolicExpression) (float64, bool) {
	const parts = 4

	items := parsed.list
	if len(items) != parts {
		return 0, false
	}

	switch items[0].atom {
	case "_":
		number, found := specialFloatingPointValues()[items[1].atom]

		return number, found
	case "fp":
		sign, signFound := bitsOf(items[1].atom)
		exponent, exponentFound := bitsOf(items[2].atom)
		mantissa, mantissaFound := bitsOf(items[3].atom)

		if !signFound || !exponentFound || !mantissaFound {
			return 0, false
		}

		return math.Float64frombits(sign<<signShift | exponent<<exponentShift | mantissa), true
	}

	return 0, false
}

// The bases of the numeric literals z3 prints.
const (
	binary      = 2
	hexadecimal = 16
)

func bitsOf(literal string) (uint64, bool) {
	const prefixLength = len("#b")

	bases := map[string]int{"#b": binary, "#x": hexadecimal}

	base, found := bases[literal[:min(prefixLength, len(literal))]]
	if !found {
		return 0, false
	}

	bits, parseError := strconv.ParseUint(literal[prefixLength:], base, 64)

	return bits, parseError == nil
}

func decodeSMTString(literal string) string {
	rest := strings.ReplaceAll(literal[1:len(literal)-1], `""`, `"`)

	var builder strings.Builder

	for {
		before, after, found := strings.Cut(rest, escapePrefix)
		builder.WriteString(before)

		if !found {
			return builder.String()
		}

		rest = decodeEscape(&builder, after)
	}
}

// escapePrefix starts a \u{...} escape of SMT-LIB 2.6 strings.
const escapePrefix = `\u{`

// decodeEscape writes the character of a \u{...} escape whose hexadecimal
// digits start text and returns the text after the escape. Text that does
// not complete an escape is written unchanged.
func decodeEscape(builder *strings.Builder, text string) string {
	digits, after, found := strings.Cut(text, "}")

	codePoint, parseError := strconv.ParseUint(digits, hexadecimal, 32)
	if !found || parseError != nil {
		builder.WriteString(escapePrefix)

		return text
	}

	if codePoint > unicode.MaxRune {
		builder.WriteRune(unicode.ReplacementChar)
	} else {
		builder.WriteRune(rune(codePoint))
	}

	return after
}
