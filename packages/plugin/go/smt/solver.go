package smt

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"math"
	"math/big"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"unicode"

	shimstringutil "github.com/microsoft/typescript-go/shim/stringutil"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/predicate"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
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

// escapedQuote is a quotation mark inside an SMT-LIB2 string literal.
const escapedQuote = `""`

// The sizes of the numbers read from the output of z3.
const (
	wordBits      = 64
	codePointBits = 32
)

// outOfMemory is what z3 writes to its standard error in place of an answer,
// before it stops, when a query needs more memory than settings.MemoryLimit.
const outOfMemory = `(error "out of memory")`

// memoryReason is the reason of a query that stopped at settings.MemoryLimit.
const memoryReason = "memory limit exhausted"

// Solver runs z3 as a child process, one process per query, with a
// deterministic resource limit (rlimit) and a limit of its memory
// (settings.MemoryLimit) instead of a wall-clock timeout. The plugin uses
// settings.ResourceLimit, and the limit of its kind for each question (WithLimit);
// tests set other limits. A solver without a path runs
// nothing and answers every query with an UnavailableError.
type Solver struct {
	// open gives the path at the first query, or is nil (OpenAtFirstQuery).
	open func() (string, error)
	// answers are what z3 wrote to the scripts asked so far, by their digest, or nil when
	// nothing is kept (Remembering).
	answers map[[sha256.Size]byte]string
	Path    string
	Rlimit  uint64
}

// OpenAtFirstQuery makes the solver ask for its path when it gets its first
// query, once: a program without a question needs no copy of z3.
func (solver *Solver) OpenAtFirstQuery(open func() (string, error)) { solver.open = open }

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

// mentionedDeclarations are the declarations of the constants that the formulas of a
// query mention. A query gets every constant of its function, and z3 needs only these.
func mentionedDeclarations(query *Query, mentioned map[string]bool) []Declaration {
	return slices.DeleteFunc(slices.Clone(query.Declarations), func(declaration Declaration) bool {
		return !mentioned[declaration.Name]
	})
}

// symbolsOf are all symbols of the formulas.
func symbolsOf(formulas []Term) map[string]bool {
	symbols := map[string]bool{}

	for _, formula := range formulas {
		for _, symbol := range Symbols(formula) {
			symbols[symbol] = true
		}
	}

	return symbols
}

// checkCommand is the check-sat command of a query: with the string tactic when a
// formula mentions a string constant. The default tactic takes far fewer steps for
// floating-point terms.
func checkCommand(mentioned []Declaration) string {
	isText := func(declaration Declaration) bool { return declaration.Sort == String }
	if slices.ContainsFunc(mentioned, isText) {
		return "(check-sat-using " + settings.StringTactic + ")\n"
	}

	return "(check-sat)\n"
}

func observedTerms(query *Query) []Term {
	terms := make([]Term, len(query.Observe))
	for index, current := range query.Observe {
		terms[index] = current.Term
	}

	return terms
}

// Script renders the SMT-LIB2 script for query. The script is a function of
// the query alone: the same query always gives the same text, and with the
// same z3 binary the same answer.
func (solver *Solver) Script(query *Query) string {
	var builder strings.Builder
	builder.WriteString("(set-option :produce-models true)\n")
	builder.WriteString(settings.StringEncodingOption)
	builder.WriteString(solver.limits())
	builder.WriteString(settings.RandomSeedOptions)

	formulas := append(slices.Clone(query.Hypotheses), query.Goal)
	formulas = append(formulas, observedTerms(query)...)

	mentioned := symbolsOf(formulas)
	declarations := mentionedDeclarations(query, mentioned)
	formulas, products := withNamedProducts(formulas, mentioned)

	for _, declaration := range slices.Concat(declarations, products.declarations) {
		fmt.Fprintf(&builder, "(declare-const %s %s)\n", declaration.Name, declaration.Sort.SMT())
	}

	// The facts come first, and then the formulas with the constants of the products.
	facts := slices.Concat(products.facts, sumFacts(formulas, formulas[len(query.Hypotheses)], mentioned))
	formulas = slices.Concat(facts, formulas)
	goalIndex := len(facts) + len(query.Hypotheses)

	texts, fit := writtenWithin(formulas, settings.LongestScriptWithoutNames)
	if !fit {
		texts = writtenOnce(formulas)
	}

	hypotheses, goal := texts[:goalIndex], texts[goalIndex]
	for _, hypothesis := range hypotheses {
		fmt.Fprintf(&builder, "(assert %s)\n", hypothesis)
	}

	fmt.Fprintf(&builder, "(assert (not %s))\n", goal)
	builder.WriteString(checkCommand(declarations))
	builder.WriteString("(get-info :reason-unknown)\n")

	if observed := texts[goalIndex+singleTerm:]; len(observed) > settings.EmptyLength {
		builder.WriteString("(get-value (" + strings.Join(observed, settings.Space) + "))\n")
	}

	return builder.String()
}

// Check decides query.
func (solver *Solver) Check(query *Query) (Result, error) {
	if AreLonger(append(slices.Clone(query.Hypotheses), query.Goal), settings.LongestQuery) {
		return Result{Reason: memoryReason, Model: nil, Status: Unknown}, nil
	}

	if simpler := withoutTexts(query); simpler != nil {
		result, checkError := solver.askNumbers(&simpler.query)
		if checkError != nil || result.Status != Disproved || simpler.isSame {
			return result, checkError
		}
	}

	return solver.askNumbers(query)
}

// Remembering is the same z3, which answers a script from memory when it was asked before:
// the answer is a function of the script. The memory lives as long as the solver that is
// returned.
func (solver *Solver) Remembering() *Solver {
	return &Solver{open: solver.opened, answers: map[[sha256.Size]byte]string{}, Path: "", Rlimit: solver.Rlimit}
}

// WithLimit is the same z3 with a limit of its steps that is never above its own.
func (solver *Solver) WithLimit(limit uint64) *Solver {
	return &Solver{open: solver.opened, answers: solver.answers, Path: "", Rlimit: min(limit, solver.Rlimit)}
}

// askNumbers asks for a query without the circuits of its sums first, which only proves.
func (solver *Solver) askNumbers(query *Query) (Result, error) {
	if simpler := withoutSums(query); simpler != nil {
		result, checkError := solver.WithLimit(settings.WithoutSumsLimit).ask(withoutRoundings(simpler))
		if checkError != nil || result.Status == Proved {
			return result, checkError
		}
	}

	return solver.ask(query)
}

// ask asks z3 for a query as it is.
func (solver *Solver) ask(query *Query) (Result, error) {
	output, runError := solver.run(solver.Script(query))
	if runError != nil {
		return Result{Reason: "", Model: nil, Status: Unknown}, runError
	}

	return parseOutput(output, query)
}

// run is what z3 writes to a script.
func (solver *Solver) run(script string) (string, error) {
	if solver.answers == nil {
		return solver.start(script)
	}

	digest := sha256.Sum256([]byte(script))
	if before, found := solver.answers[digest]; found {
		return before, nil
	}

	output, runError := solver.start(script)
	if runError == nil {
		solver.answers[digest] = output
	}

	return output, runError
}

// start runs z3 on a script.
func (solver *Solver) start(script string) (string, error) {
	path, openError := solver.opened()
	if openError != nil {
		return "", &UnavailableError{Cause: openError}
	}

	return runScript(path, script)
}

// opened is the path of z3, which the first query asks for.
func (solver *Solver) opened() (string, error) {
	if open := solver.open; open != nil {
		solver.open = nil

		path, openError := open()
		if openError != nil {
			return "", openError
		}

		solver.Path = path
	}

	return solver.Path, nil
}

// limits are the options that bound the work and the memory of z3.
func (solver *Solver) limits() string {
	return fmt.Sprintf(
		"(set-option :rlimit %d)\n(set-option :memory_max_size %d)\n", solver.Rlimit, settings.MemoryLimit,
	)
}

// runScript runs the z3 binary at path on an SMT-LIB2 script given on stdin
// and returns its standard output, with outOfMemory behind it when z3 stopped
// for that reason. Only a failure to start z3 is an error: z3 reports problems
// with the script in its output. z3 runs with an empty environment, so no
// variable of the build environment reaches the solver (on Windows, os/exec
// still adds SYSTEMROOT, which the system needs to load a program).
func runScript(path, script string) (string, error) {
	if path == "" {
		return "", &UnavailableError{Cause: os.ErrNotExist}
	}

	// z3 is bounded by its deterministic rlimit, never by a deadline, so the
	// process has no cancellation context.
	command := exec.CommandContext(context.Background(), path, "-in", "-smt2")
	command.Stdin = strings.NewReader(script)
	command.Env = []string{}

	var output, errorOutput bytes.Buffer

	command.Stdout, command.Stderr = &output, &errorOutput
	runError := command.Run()

	// z3 ran when the error is an exit code. Every other error, also one about
	// the file of an absolute path, says that it did not.
	if _, isExitCode := errors.AsType[*exec.ExitError](runError); runError != nil && !isExitCode {
		return "", &UnavailableError{Cause: runError}
	}

	if strings.HasPrefix(errorOutput.String(), outOfMemory) {
		return output.String() + outOfMemory, nil
	}

	return output.String(), nil
}

func parseOutput(output string, query *Query) (Result, error) {
	if strings.HasPrefix(output, outOfMemory) {
		return Result{Reason: memoryReason, Model: nil, Status: Unknown}, nil
	}

	expressions, parseError := parseSymbolicExpressions(output)
	if parseError != nil || len(expressions) == settings.EmptyLength {
		return unanswered(), &OutputError{Message: fmt.Sprintf("z3: unreadable output %q", output)}
	}

	head := expressions[satisfiabilityAnswer].atom

	reason := ""
	if len(expressions) > reasonAnswer && len(expressions[reasonAnswer].list) == pairLength {
		reason = strings.Trim(expressions[reasonAnswer].list[pairValue].atom, settings.QuotationMark)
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
	if len(expressions) <= valuesAnswer || len(query.Observe) == settings.EmptyLength {
		return nil
	}

	var model []Value

	pairs := expressions[valuesAnswer].list
	for index, observed := range query.Observe {
		if index >= len(pairs) || len(pairs[index].list) != pairLength {
			break
		}

		model = append(model, Value{Label: observed.Label, Text: observed.render(pairs[index].list[pairValue])})
	}

	return model
}

// render is the value of an observed term as JavaScript writes it.
func (observed *Observed) render(value symbolicExpression) string {
	if observed.Term.madeFrom().bigInteger {
		return bigIntegerText(value)
	}

	return renderValue(value)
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

	index := settings.StartOfText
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
		return parseList(text, index+len(settings.OpenParenthesis))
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
			return symbolicExpression{atom: "", list: items, isList: true}, index + len(settings.CloseParenthesis), nil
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
	end := index + len(settings.QuotationMark)
	for end < len(text) {
		rest := text[end:]
		if strings.HasPrefix(rest, escapedQuote) {
			end += len(escapedQuote)

			continue
		}

		if strings.HasPrefix(rest, settings.QuotationMark) {
			closing := end + len(settings.QuotationMark)

			return atom(text[index:closing]), closing, nil
		}

		end++
	}

	return atom(""), end, &OutputError{Message: "unterminated string"}
}

// renderValue renders a model value as JavaScript source text.
func renderValue(parsed symbolicExpression) string {
	if !parsed.isList {
		if strings.HasPrefix(parsed.atom, settings.QuotationMark) {
			return quoteText(decodeSMTString(parsed.atom))
		}

		return parsed.atom
	}

	if number, found := floatingPointValue(parsed); found {
		return predicate.FormatNumber(number)
	}

	return longText(parsed)
}

// The operations by which z3 gives a text that is too long to write out.
const (
	joinedText      = "str.++"
	repeatedText    = "str.power"
	repeatedPart    = 1
	repeatedCount   = 2
	repeatedLength  = 3
	operationOfText = 0
)

// longText renders a text z3 gives as parts and repetitions as the JavaScript
// expression that makes it, such as "a".repeat(9007199254740991).
func longText(parsed symbolicExpression) string {
	items := parsed.list

	switch {
	case len(items) == repeatedLength && items[operationOfText].atom == repeatedText:
		return renderValue(items[repeatedPart]) + ".repeat(" + items[repeatedCount].atom + ")"
	case len(items) > singleTerm && items[operationOfText].atom == joinedText:
		parts := make([]string, settings.EmptyLength, len(items))
		for _, item := range items[repeatedPart:] {
			parts = append(parts, renderValue(item))
		}

		return strings.Join(parts, " + ")
	default:
		return "?"
	}
}

// bigIntegerText renders a value of the type bigint that Number converts to a
// number of the model: the number itself, or for an infinite one 2n ** 1024n or
// its negative.
func bigIntegerText(parsed symbolicExpression) string {
	number, found := floatingPointValue(parsed)

	switch {
	case !found:
		return "?"
	case math.IsInf(number, settings.PositiveSign):
		return "2n ** 1024n"
	case math.IsInf(number, settings.NegativeSign):
		return "-(2n ** 1024n)"
	default:
	}

	integer, _ := big.NewFloat(number).Int(nil)

	return integer.String() + "n"
}

// specialFloatingPointValues are the z3 spellings of the binary64 values
// without a bit pattern literal.
func specialFloatingPointValues() map[string]float64 {
	return map[string]float64{
		"+zero": settings.Zero,
		"-zero": math.Copysign(settings.Zero, settings.NegativeSign),
		"+oo":   math.Inf(settings.PositiveSign),
		"-oo":   math.Inf(settings.NegativeSign),
		"NaN":   math.NaN(),
	}
}

// floatingPointValue converts a z3 floating-point model value to float64.
func floatingPointValue(parsed symbolicExpression) (float64, bool) {
	items := parsed.list
	if len(items) != floatingPointParts {
		return settings.Zero, false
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
			return settings.Zero, false
		}

		return math.Float64frombits(sign<<signShift | exponent<<exponentShift | mantissa), true
	default:
		return settings.Zero, false
	}
}

func bitsOf(literal string) (uint64, bool) {
	const prefixLength = len("#b")

	bases := map[string]int{"#b": settings.BinaryBase, "#x": settings.HexadecimalBase}

	base, found := bases[literal[:min(prefixLength, len(literal))]]
	if !found {
		return settings.Zero, false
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

	builder.WriteString(settings.QuotationMark)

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
			builder.WriteString(unquoted(quoted))
		}
	}

	builder.WriteString(settings.QuotationMark)

	return builder.String()
}

// unquoted is a quoted text without the quotation marks around it.
func unquoted(quoted string) string {
	return strings.TrimSuffix(strings.TrimPrefix(quoted, settings.QuotationMark), settings.QuotationMark)
}

// decodeSMTString is the text of a string literal of z3, in the form TypeScript
// keeps a text in: a surrogate pair is its one character, and a lone surrogate
// three bytes that are not valid UTF-8.
func decodeSMTString(literal string) string {
	rest := strings.ReplaceAll(unquoted(literal), escapedQuote, settings.QuotationMark)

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

	codePoint, parseError := strconv.ParseUint(digits, settings.HexadecimalBase, codePointBits)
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
