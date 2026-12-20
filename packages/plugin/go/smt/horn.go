package smt

import (
	"fmt"
	"slices"
	"strings"
)

// Relation is an uninterpreted predicate of a system of constrained Horn
// clauses: the loop invariant the solver searches for.
type Relation struct {
	Name  string
	Sorts []Sort
}

// Application is a relation applied to arguments.
type Application struct {
	Relation  string
	Arguments []Term
}

// Clause is a constrained Horn clause: the premises and the constraints imply
// the head, or false when the head is nil (a query). Every constant the
// clause mentions is universally quantified in it.
type Clause struct {
	Head        *Application
	Premises    []Application
	Constraints []Term
}

// HornQuery is a system of constrained Horn clauses. Declarations give the
// sorts of the constants the clauses mention; each clause quantifies its own.
type HornQuery struct {
	Declarations []Declaration
	Relations    []Relation
	Clauses      []Clause
}

// hornOptions selects Spacer, the CHC engine of z3 (the engine parameter of
// the fp module, z3 -pm:fp of the pinned binary), and pins its seed
// (fp.spacer.random_seed, default 0) next to the seeds of the SMT core and
// the SAT solver it uses.
const hornOptions = "(set-option :fp.engine spacer)\n(set-option :fp.spacer.random_seed 0)\n"

// HornScript renders a system of constrained Horn clauses as SMT-LIB2: each
// relation is a declare-fun returning Bool and each clause an assertion
// universally closed over the constants it mentions, in declaration order.
// The system is satisfiable (sat) when an interpretation of the relations
// satisfies every clause, an inductive invariant that keeps every query
// false; unsat is a derivation of false.
func (solver *Solver) HornScript(query *HornQuery) string {
	var builder strings.Builder
	builder.WriteString(hornOptions)
	fmt.Fprintf(&builder, "(set-option :rlimit %d)\n", solver.Rlimit)
	builder.WriteString(randomSeeds)

	for _, relation := range query.Relations {
		sorts := make([]string, emptyLength, len(relation.Sorts))
		for _, sort := range relation.Sorts {
			sorts = append(sorts, sort.SMT())
		}

		fmt.Fprintf(&builder, "(declare-fun %s (%s) Bool)\n", relation.Name, strings.Join(sorts, space))
	}

	for _, clause := range query.Clauses {
		builder.WriteString("(assert " + clauseText(clause, query.Declarations) + ")\n")
	}

	builder.WriteString("(check-sat)\n(get-info :reason-unknown)\n")

	return builder.String()
}

// clauseText renders one clause, quantified over the constants it mentions.
func clauseText(clause Clause, declarations []Declaration) string {
	body := slices.Clone(clause.Constraints)
	for _, premise := range clause.Premises {
		body = append(body, premise.term())
	}

	head := BooleanLiteral(false)
	if clause.Head != nil {
		head = clause.Head.term()
	}

	implication := apply(Boolean, "=>", And(body...), head)

	mentioned := map[string]bool{}
	for _, symbol := range Symbols(implication) {
		mentioned[symbol] = true
	}

	bound := make([]string, emptyLength, len(mentioned))

	for _, declaration := range declarations {
		if mentioned[declaration.Name] {
			bound = append(bound, openParenthesis+declaration.Name+space+declaration.Sort.SMT()+closeParenthesis)
		}
	}

	if len(bound) == emptyLength {
		return implication.Text
	}

	return "(forall (" + strings.Join(bound, space) + ") " + implication.Text + closeParenthesis
}

// term is the application as a boolean term.
func (application *Application) term() Term {
	if len(application.Arguments) == emptyLength {
		return term(application.Relation, Boolean)
	}

	return apply(Boolean, application.Relation, application.Arguments...)
}

// CheckHorn decides a system of constrained Horn clauses with Spacer: Proved
// when it is satisfiable (an invariant exists), Disproved when false is
// derivable, Unknown otherwise.
func (solver *Solver) CheckHorn(query *HornQuery) (Result, error) {
	output, runError := runScript(solver.Path, solver.HornScript(query))
	if runError != nil {
		return unanswered(), runError
	}

	expressions, parseError := parseSymbolicExpressions(output)
	if parseError != nil || len(expressions) == emptyLength {
		return unanswered(), &OutputError{Message: fmt.Sprintf("z3: unreadable output %q", output)}
	}

	reason := ""
	if len(expressions) > reasonAnswer && len(expressions[reasonAnswer].list) == pairLength {
		reason = strings.Trim(expressions[reasonAnswer].list[pairValue].atom, quote)
	}

	switch expressions[satisfiabilityAnswer].atom {
	case "sat":
		return Result{Reason: "", Model: nil, Status: Proved}, nil
	case "unsat":
		return Result{Reason: "", Model: nil, Status: Disproved}, nil
	case unknownAnswer:
		return Result{Reason: unknownReason(reason), Model: nil, Status: Unknown}, nil
	default:
	}

	return unanswered(), &OutputError{Message: fmt.Sprintf("z3: unexpected answer %q", output)}
}

// Symbols returns the symbols of a term in order, without the contents of
// string literals: the operators and the constants it mentions.
func Symbols(current Term) []string {
	var symbols []string

	scanSymbols(current.Text, func(symbol string) string {
		symbols = append(symbols, symbol)

		return symbol
	})

	return symbols
}

// Substitute replaces every constant named in replacements, as a whole
// symbol outside string literals, by its replacement.
func Substitute(current Term, replacements map[string]Term) Term {
	text := scanSymbols(current.Text, func(symbol string) string {
		if replacement, found := replacements[symbol]; found {
			return replacement.Text
		}

		return symbol
	})

	return term(text, current.Sort)
}

// scanSymbols rewrites every symbol of an SMT-LIB2 text with rewrite and
// copies parentheses, white space and string literals unchanged.
func scanSymbols(text string, rewrite func(symbol string) string) string {
	var builder strings.Builder

	for index := startOfText; index < len(text); {
		switch {
		case text[index] == '"':
			end := stringLiteralEnd(text, index)
			builder.WriteString(text[index:end])
			index = end
		case isDelimiter(text[index]):
			builder.WriteByte(text[index])
			index++
		default:
			end := symbolEnd(text, index)
			builder.WriteString(rewrite(text[index:end]))
			index = end
		}
	}

	return builder.String()
}

// symbolEnd is the position after the symbol that starts at start.
func symbolEnd(text string, start int) int {
	end := start
	for end < len(text) && !isDelimiter(text[end]) {
		end++
	}

	return end
}

// isDelimiter reports whether a character ends a symbol: a quote, a
// parenthesis or white space.
func isDelimiter(character byte) bool {
	return character == '"' || character == '(' || character == ')' || isSeparator(character)
}

// stringLiteralEnd is the position after the string literal that starts at
// start; "" inside it is an escaped quote.
func stringLiteralEnd(text string, start int) int {
	for end := start + len(quote); end < len(text); end++ {
		if text[end] != '"' {
			continue
		}

		if end+len(quote) < len(text) && text[end+len(quote)] == '"' {
			end++

			continue
		}

		return end + len(quote)
	}

	return len(text)
}

// Conjuncts splits a term at its top-level and into the terms it requires,
// in order. A term that is not a conjunction is its only conjunct.
func Conjuncts(current Term) []Term {
	parts := listParts(current.Text)
	if len(parts) == emptyLength || parts[firstElement] != "and" {
		return []Term{current}
	}

	var conjuncts []Term
	for _, argument := range parts[firstElement+singleTerm:] {
		conjuncts = append(conjuncts, Conjuncts(term(argument, Boolean))...)
	}

	return conjuncts
}

// Relax turns a strict comparison of two doubles into the comparison that
// also holds when they are equal (< into <=, > into >=), and reports false
// for any other term.
func Relax(current Term) (Term, bool) {
	relaxed := map[string]string{floatLessThan: "fp.leq", floatGreaterThan: floatGreaterOrEqual}

	parts := listParts(current.Text)
	if len(parts) == emptyLength {
		return current, false
	}

	weaker, found := relaxed[parts[firstElement]]
	if !found {
		return current, false
	}

	parts[firstElement] = weaker

	return term(openParenthesis+strings.Join(parts, space)+closeParenthesis, Boolean), true
}

// listParts returns the head and the arguments of a list, or nothing for an
// atom.
func listParts(text string) []string {
	if !strings.HasPrefix(text, openParenthesis) || !strings.HasSuffix(text, closeParenthesis) {
		return nil
	}

	inner := text[len(openParenthesis) : len(text)-len(closeParenthesis)]

	var parts []string

	for index := skipSeparators(inner, startOfText); index < len(inner); index = skipSeparators(inner, index) {
		end := expressionEnd(inner, index)
		parts = append(parts, inner[index:end])
		index = end
	}

	return parts
}

// expressionEnd is the position after the expression that starts at start.
func expressionEnd(text string, start int) int {
	depth := emptyLength

	for index := start; index < len(text); {
		switch {
		case text[index] == '"':
			index = stringLiteralEnd(text, index)
		case text[index] == '(':
			depth++
			index++
		case text[index] == ')':
			depth--
			index++
		case isSeparator(text[index]) && depth == emptyLength:
			return index
		default:
			index++
		}

		if depth == emptyLength && text[index-singleTerm] == ')' {
			return index
		}
	}

	return len(text)
}
