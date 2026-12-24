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

	shimstringutil "github.com/microsoft/typescript-go/shim/stringutil"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/predicate"
)

// The answers of z3 to a script, in order: sat, unsat or unknown, then
// (:reason-unknown "text"), then the list of (term value) pairs of get-value.
const (
	satisfiabilityAnswer = 0
	reasonAnswer         = 1
	valuesAnswer         = 2
	// A pair is a list of a key and its value.
	pairLength = 2
	pairValue  = 1
)

// The parts of a floating-point value z3 prints: (_ +zero 11 53) or
// (fp sign exponent mantissa).
const (
	floatingPointParts = 4
	floatingPointKind  = 0
	specialName        = 1
	signPart           = 1
	exponentPart       = 2
	mantissaPart       = 3
)

// unknownAnswer is the answer of z3 when it decides nothing.
const unknownAnswer = "unknown"

// The quotes of an SMT-LIB2 string literal, in which "" is an escaped quote.
const (
	quote        = `"`
	escapedQuote = `""`
)

// The sizes of the numbers read from the output of z3.
const (
	wordBits      = 64
	codePointBits = 32
)

// ResourceLimit is z3's deterministic resource limit (rlimit) per query, a
// constant of the plugin source: no option of a project changes it. Of the
// queries of tests/fixtures z3 5.5.0 decides, the one of Spacer for
// assignedInLoop in propagation-lost needs the most, 58,401,838
// (docs/performance.md).
const ResourceLimit = 70_000_000

// Solver runs z3 as a child process, one process per query, with a
// deterministic resource limit (rlimit) instead of a wall-clock timeout. The
// plugin uses ResourceLimit; tests set other limits.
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

// randomSeeds pins the seeds of the SMT core (smt.random_seed) and of the SAT
// solver the floating-point theory is bit-blasted into (sat.random_seed). Both
// default to 0 (z3 parameter reference,
// https://microsoft.github.io/z3guide/programming/Parameters, and z3 -pm:smt,
// z3 -pm:sat of the pinned binary); the script states them so that the answer
// never depends on a default.
const randomSeeds = "(set-option :smt.random_seed 0)\n(set-option :sat.random_seed 0)\n"

// stringTactic decides a query that declares a string constant: the
// floating-point terms are bit-blasted first (fpa2bv), then the SMT core solves
// the bit-vector and string constraints. z3 5.5.0 made theory_nseq its only
// string solver (its RELEASE_NOTES.md, "Version 5.5.0"), and its default tactic,
// which leaves floating point to theory_fpa beside theory_nseq, answered
// unknown ("incomplete (theory nseq)") on goals z3 4.13.4 decided
// (TestStringAndFloatingPointQueryIsDecided). A query without a string keeps
// the default tactic.
const stringTactic = "(then simplify fpa2bv smt)"

// checkCommand is the check-sat command of a query: with the string tactic
// when the query declares a string constant.
func checkCommand(query *Query) string {
	for _, declaration := range query.Declarations {
		if declaration.Sort == String {
			return "(check-sat-using " + stringTactic + ")\n"
		}
	}

	return "(check-sat)\n"
}

// Script renders the SMT-LIB2 script for query. The script is a function of
// the query alone: the same query always gives the same text, and with the
// same z3 binary the same answer.
func (solver *Solver) Script(query *Query) string {
	var builder strings.Builder
	builder.WriteString("(set-option :produce-models true)\n")
	fmt.Fprintf(&builder, "(set-option :rlimit %d)\n", solver.Rlimit)
	builder.WriteString(randomSeeds)

	for _, declaration := range query.Declarations {
		fmt.Fprintf(&builder, "(declare-const %s %s)\n", declaration.Name, declaration.Sort.SMT())
	}

	for _, hypothesis := range query.Hypotheses {
		fmt.Fprintf(&builder, "(assert %s)\n", hypothesis.Text)
	}

	fmt.Fprintf(&builder, "(assert (not %s))\n", query.Goal.Text)
	builder.WriteString(checkCommand(query))
	builder.WriteString("(get-info :reason-unknown)\n")

	if len(query.Observe) > emptyLength {
		observed := make([]string, emptyLength, len(query.Observe))
		for _, current := range query.Observe {
			observed = append(observed, current.Term.Text)
		}

		builder.WriteString("(get-value (" + strings.Join(observed, space) + "))\n")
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
// z3 reports problems with the script in its output. z3 runs with an empty
// environment, so no variable of the build environment reaches the solver
// (on Windows, os/exec still adds SYSTEMROOT, which the system needs to load
// a program).
func runScript(path, script string) (string, error) {
	// z3 is bounded by its deterministic rlimit, never by a deadline, so the
	// process has no cancellation context.
	command := exec.CommandContext(context.Background(), path, "-in", "-smt2")
	command.Stdin = strings.NewReader(script)
	command.Env = []string{}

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
	if parseError != nil || len(expressions) == emptyLength {
		return unanswered(), &OutputError{Message: fmt.Sprintf("z3: unreadable output %q", output)}
	}

	head := expressions[satisfiabilityAnswer].atom

	reason := ""
	if len(expressions) > reasonAnswer && len(expressions[reasonAnswer].list) == pairLength {
		reason = strings.Trim(expressions[reasonAnswer].list[pairValue].atom, quote)
	}

	switch head {
	case "unsat":
		return Result{Reason: "", Model: nil, Status: Proved}, nil
	case unknownAnswer:
		return Result{Reason: unknownReason(reason), Model: nil, Status: Unknown}, nil
	case "sat":
		return Result{Reason: "", Model: counterexample(expressions, query), Status: Disproved}, nil
	default:
	}

	return unanswered(), &OutputError{Message: fmt.Sprintf("z3: unexpected answer %q (output %q)", head, output)}
}

func unanswered() Result { return Result{Reason: "", Model: nil, Status: Unknown} }

func unknownReason(reason string) string {
	if reason == "" {
		return unknownAnswer
	}

	if strings.Contains(reason, "max. resource limit") || strings.Contains(reason, "canceled") {
		return "resource limit (rlimit) exhausted"
	}

	return reason
}

// counterexample reads the observed values from the answer to get-value.
func counterexample(expressions []symbolicExpression, query *Query) []Value {
	if len(expressions) <= valuesAnswer || len(query.Observe) == emptyLength {
		return nil
	}

	var model []Value

	pairs := expressions[valuesAnswer].list
	for index, observed := range query.Observe {
		if index >= len(pairs) || len(pairs[index].list) != pairLength {
			break
		}

		model = append(model, Value{Label: observed.Label, Text: renderValue(pairs[index].list[pairValue])})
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

	index := startOfText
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
		return parseList(text, index+len(openParenthesis))
	case '"':
		return parseStringAtom(text, index)
	default:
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
			return symbolicExpression{atom: "", list: items, isList: true}, index + len(closeParenthesis), nil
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
	end := index + len(quote)
	for end < len(text) {
		rest := text[end:]
		if strings.HasPrefix(rest, escapedQuote) {
			end += len(escapedQuote)

			continue
		}

		if strings.HasPrefix(rest, quote) {
			closing := end + len(quote)

			return atom(text[index:closing]), closing, nil
		}

		end++
	}

	return atom(""), end, &OutputError{Message: "unterminated string"}
}

// renderValue renders a model value as JavaScript source text.
func renderValue(parsed symbolicExpression) string {
	if !parsed.isList {
		if strings.HasPrefix(parsed.atom, quote) {
			return quoteText(decodeSMTString(parsed.atom))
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
		"+zero": zero,
		"-zero": math.Copysign(zero, negativeSign),
		"+oo":   math.Inf(positiveSign),
		"-oo":   math.Inf(negativeSign),
		"NaN":   math.NaN(),
	}
}

// floatingPointValue converts a z3 floating-point model value to float64.
func floatingPointValue(parsed symbolicExpression) (float64, bool) {
	items := parsed.list
	if len(items) != floatingPointParts {
		return zero, false
	}

	switch items[floatingPointKind].atom {
	case "_":
		number, found := specialFloatingPointValues()[items[specialName].atom]

		return number, found
	case "fp":
		sign, signFound := bitsOf(items[signPart].atom)
		exponent, exponentFound := bitsOf(items[exponentPart].atom)
		mantissa, mantissaFound := bitsOf(items[mantissaPart].atom)

		if !signFound || !exponentFound || !mantissaFound {
			return zero, false
		}

		return math.Float64frombits(sign<<signShift | exponent<<exponentShift | mantissa), true
	default:
		return zero, false
	}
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
		return zero, false
	}

	bits, parseError := strconv.ParseUint(literal[prefixLength:], base, wordBits)

	return bits, parseError == nil
}

// quoteText renders text in quotation marks, as a string literal of JavaScript.
// strconv.Quote writes two escapes JavaScript reads as another text, \a and the
// eight digits of \U000e0001, and UTF-8 has no bytes for a lone surrogate. Such a
// character is written as its UTF-16 code units.
func quoteText(text string) string {
	var builder strings.Builder

	builder.WriteString(quote)

	for rest := text; rest != ""; {
		character, size := shimstringutil.DecodeJSStringRune(rest)
		rest = rest[size:]

		switch {
		case character == '\a', shimstringutil.IsSurrogate(character):
			fmt.Fprintf(&builder, `\u%04x`, character)
		case character > largestUnit && !strconv.IsPrint(character):
			high, low := shimstringutil.CodePointToSurrogatePair(character)
			fmt.Fprintf(&builder, `\u%04x\u%04x`, high, low)
		default:
			quoted := strconv.Quote(string(character))
			builder.WriteString(strings.TrimSuffix(strings.TrimPrefix(quoted, quote), quote))
		}
	}

	builder.WriteString(quote)

	return builder.String()
}

// decodeSMTString is the text of a string literal of z3, in the form TypeScript
// keeps a text in: a surrogate pair is its one character, and a lone surrogate
// three bytes that are not valid UTF-8.
func decodeSMTString(literal string) string {
	rest := strings.ReplaceAll(strings.TrimSuffix(strings.TrimPrefix(literal, quote), quote), escapedQuote, quote)

	var builder strings.Builder

	for {
		before, after, found := strings.Cut(rest, escapePrefix)
		builder.WriteString(before)

		if !found {
			return shimstringutil.CombineSurrogatePairs(builder.String())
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

	codePoint, parseError := strconv.ParseUint(digits, hexadecimal, codePointBits)
	if !found || parseError != nil {
		builder.WriteString(escapePrefix)

		return text
	}

	if codePoint > unicode.MaxRune {
		builder.WriteRune(unicode.ReplacementChar)
	} else {
		builder.WriteString(shimstringutil.EncodeJSStringRune(rune(codePoint)))
	}

	return after
}
