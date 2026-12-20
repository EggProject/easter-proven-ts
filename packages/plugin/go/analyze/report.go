package analyze

import (
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/diagnostic"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

func isStatement(node *shimast.Node) bool {
	return node.Kind >= shimast.KindFirstStatement && node.Kind <= shimast.KindLastStatement ||
		node.Kind == shimast.KindBlock
}

func isTypeNode(node *shimast.Node) bool {
	return node.Kind >= shimast.KindFirstTypeNode && node.Kind <= shimast.KindLastTypeNode
}

func isAssignmentOperator(kind shimast.Kind) bool {
	return kind >= shimast.KindFirstAssignment && kind <= shimast.KindLastAssignment
}

// isStandardLibraryFile reports whether file is one of TypeScript's lib.*.d.ts files.
func isStandardLibraryFile(file *shimast.SourceFile) bool {
	return file != nil && file.IsDeclarationFile && strings.HasPrefix(filepath.Base(string(file.FileName())), "lib.")
}

// assignedNames returns the names of every identifier assigned in node
// (=, compound assignments, ++ and --), outside nested functions.
func assignedNames(node *shimast.Node) map[string]bool {
	names := map[string]bool{}

	var visit func(current *shimast.Node, nested bool)

	visit = func(current *shimast.Node, nested bool) {
		if target := assignmentTarget(current); target != nil && !nested {
			names[target.Text()] = true
		}

		current.ForEachChild(func(child *shimast.Node) bool {
			visit(child, nested || shimast.IsFunctionLike(child))

			return false
		})
	}
	visit(node, false)

	return names
}

// assignmentTarget returns the identifier a node assigns, or nil.
func assignmentTarget(node *shimast.Node) *shimast.Node {
	target := assignedExpression(node)
	if target == nil {
		return nil
	}

	target = skipOuter(target)
	if target.Kind != shimast.KindIdentifier {
		return nil
	}

	return target
}

// assignedExpression returns the expression a node assigns (=, compound
// assignments, ++, -- and the binding of for...in and for...of), or nil.
func assignedExpression(node *shimast.Node) *shimast.Node {
	switch node.Kind {
	case shimast.KindBinaryExpression:
		if isAssignmentOperator(node.AsBinaryExpression().OperatorToken.Kind) {
			return node.AsBinaryExpression().Left
		}
	case shimast.KindPrefixUnaryExpression:
		if operator := node.AsPrefixUnaryExpression().Operator; operator == shimast.KindPlusPlusToken ||
			operator == shimast.KindMinusMinusToken {
			return node.AsPrefixUnaryExpression().Operand
		}
	case shimast.KindPostfixUnaryExpression:
		return node.AsPostfixUnaryExpression().Operand
	case shimast.KindForInStatement, shimast.KindForOfStatement:
		return node.AsForInOrOfStatement().Initializer
	default:
	}

	return nil
}

// scopeNames are the names scanScope finds in a scope.
type scopeNames struct {
	// volatile are the bindings that nested functions assign.
	volatile map[string]bool
	// unstable are the names mentioned anywhere other than a read.
	unstable map[string]bool
	// escaping are the names a nested function mentions other than a read: it
	// can alias or change the value whenever it is called.
	escaping map[string]bool
	// inlined reports whether a function is analysed as code of the scope
	// (the callback of an inlined forEach).
	inlined func(function *shimast.Node) bool
}

// scanScope finds, by name, the bindings that nested functions assign
// (volatile) and the bindings mentioned anywhere other than a read: for...of,
// values[index], a field read, values.length, or a modelled array method
// (map, filter, flatMap, every, some, find, includes) with one callback of at
// most one parameter. An array or object literal stored in such a binding
// could be changed or aliased, so its known contents are not kept. Matching
// by name only makes both sets larger, never smaller.
func scanScope(scope *shimast.Node, inlined func(function *shimast.Node) bool) scopeNames {
	names := scopeNames{
		volatile: map[string]bool{}, unstable: map[string]bool{}, escaping: map[string]bool{}, inlined: inlined,
	}
	if scope != nil {
		names.scanOwn(scope)
	}

	return names
}

// scanOwn scans code of the scope itself, outside nested functions and class
// static blocks.
func (names scopeNames) scanOwn(node *shimast.Node) {
	names.recordArrayUse(node)
	node.ForEachChild(func(child *shimast.Node) bool {
		if shimast.IsFunctionLike(child) && !names.inlined(child) ||
			child.Kind == shimast.KindClassStaticBlockDeclaration {
			names.scanNested(child)
		} else {
			names.scanOwn(child)
		}

		return false
	})
}

// scanNested scans code in a nested function or class static block: the
// bindings it assigns are volatile.
func (names scopeNames) scanNested(node *shimast.Node) {
	if target := assignmentTarget(node); target != nil {
		names.volatile[target.Text()] = true
	}

	names.recordArrayUse(node)

	if node.Kind == shimast.KindIdentifier && !isArrayRead(node) {
		names.escaping[node.Text()] = true
	}

	node.ForEachChild(func(child *shimast.Node) bool {
		names.scanNested(child)

		return false
	})
}

// recordArrayUse records an identifier mentioned anywhere other than an
// array read.
func (names scopeNames) recordArrayUse(node *shimast.Node) {
	if node.Kind == shimast.KindIdentifier && !isArrayRead(node) {
		names.unstable[node.Text()] = true
	}
}

func isArrayRead(identifier *shimast.Node) bool {
	parent := identifier.Parent
	if parent == nil {
		return false
	}

	switch parent.Kind {
	case shimast.KindVariableDeclaration:
		return parent.Name() == identifier
	case shimast.KindForOfStatement:
		return parent.AsForInOrOfStatement().Expression == identifier
	case shimast.KindElementAccessExpression:
		return isReadOf(parent, identifier) && assignmentTarget(parent.Parent) == nil
	case shimast.KindPropertyAccessExpression:
		return isReadOf(parent, identifier) && isArrayPropertyRead(parent)
	default:
		return false
	}
}

// isReadOf reports whether access reads a property or an element of
// identifier without writing it.
func isReadOf(access, identifier *shimast.Node) bool {
	return access.Expression() == identifier && !isWriteTarget(access)
}

// isArrayPropertyRead reports whether a property access reads a field or the
// length, or calls a modelled array method with one callback of at most one
// parameter (or includes with one argument). Calling any other method could
// change the object.
func isArrayPropertyRead(access *shimast.Node) bool {
	call := access.Parent
	if call == nil || call.Kind != shimast.KindCallExpression || call.Expression() != access {
		return true
	}

	name := access.AsPropertyAccessExpression().Name().Text()
	if name == toSortedMethod || name == reduceMethod || name == reduceRightMethod {
		return true
	}

	if !isArrayOperationName(name) || len(call.Arguments()) != singleArgument {
		return false
	}

	return name == includesMethod || isCallback(skipOuter(call.Arguments()[firstElement]))
}

// isWriteTarget reports whether node is the target of an assignment,
// ++, -- or delete.
func isWriteTarget(node *shimast.Node) bool {
	parent := node.Parent
	for parent != nil && parent.Kind == shimast.KindParenthesizedExpression {
		node, parent = parent, parent.Parent
	}

	if parent == nil {
		return false
	}

	switch parent.Kind {
	case shimast.KindBinaryExpression:
		return isAssignmentOperator(parent.AsBinaryExpression().OperatorToken.Kind) &&
			parent.AsBinaryExpression().Left == node
	case shimast.KindPrefixUnaryExpression, shimast.KindPostfixUnaryExpression, shimast.KindDeleteExpression:
		return true
	default:
		return false
	}
}

// parseNumericLiteral reads a JavaScript numeric literal exactly as the
// engine does (decimal, exponent, hex, octal, binary, separators).
func parseNumericLiteral(text string) (float64, error) {
	// The bases of the prefixed literals, and the size of the numbers read.
	const hexadecimal, octal, binary, integerBits, doubleBits, noNumber = 16, 8, 2, 64, 64, 0

	digits := strings.ReplaceAll(text, "_", "")

	lower := strings.ToLower(digits)
	for _, prefix := range []struct {
		text string
		base int
	}{{"0x", hexadecimal}, {"0o", octal}, {"0b", binary}} {
		if strings.HasPrefix(lower, prefix.text) {
			parsed, parseError := strconv.ParseUint(digits[len(prefix.text):], prefix.base, integerBits)
			if parseError != nil {
				return noNumber, fmt.Errorf("numeric literal %q: %w", text, parseError)
			}

			return float64(parsed), nil
		}
	}

	parsed, parseError := strconv.ParseFloat(digits, doubleBits)
	if parseError != nil {
		return noNumber, fmt.Errorf("numeric literal %q: %w", text, parseError)
	}

	return parsed, nil
}

// finish runs the solver on every obligation and reports CP100 or CP200.
func (analyzer *Analyzer) finish(prover *prover) {
	for index := range prover.obligations {
		analyzer.decide(prover, &prover.obligations[index])
	}
}

func (analyzer *Analyzer) decide(prover *prover, current *obligation) {
	location := analyzer.location(prover.file, current.node)
	condition := current.condition
	unproven := func(reason, candidate, suggestion string) {
		analyzer.reportUnproven(prover.file, current.node, &diagnostic.UnprovenReport{
			Location:   location,
			Function:   prover.name,
			Obligation: current.what,
			Condition:  condition,
			Hypotheses: prover.hypothesisText,
			Reason:     reason,
			Candidate:  candidate,
			Suggestion: suggestion,
		})
	}

	result, solveError := analyzer.solve(prover, current)
	if solveError != nil {
		unproven("the solver failed: "+solveError.Error(), "", "check the z3 installation (see the z3Path option)")

		return
	}

	if analyzer.decidedAfterLoops(prover, current, result) {
		return
	}

	switch result.Status {
	case smt.Proved:
		analyzer.proved++
	case smt.Unknown:
		unproven("z3 answered unknown: "+result.Reason, "", suggestionForUnknown(result.Reason))
	case smt.Disproved:
		counterexample := renderModel(result.Model, current.shows)

		unknown := prover.opaqueMentions(current)
		if len(unknown) > emptyLength {
			unproven(
				"the proof depends on values the prover does not analyse: "+strings.Join(unknown, ", "),
				counterexample,
				"guard the value before using it, for example with a comparison that throws or falls back",
			)

			return
		}

		report := diagnostic.DisprovedReport{
			Location:       location,
			Function:       prover.name,
			Obligation:     current.what,
			Condition:      condition,
			Hypotheses:     prover.hypothesisText,
			Counterexample: counterexample,
		}
		analyzer.report(prover.file, current.node, diagnostic.Disproved, report.Format())
	default:
	}
}

// solve asks z3 whether the hypotheses and the path prove an obligation.
func (analyzer *Analyzer) solve(prover *prover, current *obligation) (smt.Result, error) {
	result, solveError := analyzer.solver.Check(&smt.Query{
		Declarations: prover.declarations,
		Hypotheses:   slices.Concat(prover.hypotheses, current.path),
		Goal:         current.goal,
		Observe:      observedFor(prover.observe, current),
	})
	if solveError != nil {
		return result, fmt.Errorf("deciding %s: %w", current.what, solveError)
	}

	return result, nil
}

// decidedAfterLoops decides an obligation the first query does not prove
// when it depends on the state of loops, and reports whether it did.
func (analyzer *Analyzer) decidedAfterLoops(prover *prover, current *obligation, result smt.Result) bool {
	if result.Status == smt.Proved {
		return false
	}

	loops := prover.dependentLoops(current)
	if len(loops) == emptyLength {
		return false
	}

	analyzer.decideAfterLoops(prover, current, loops, allowedState(result, current.shows))

	return true
}

// allowedState describes the counterexample of a query whose loop states
// are only constrained by their invariants: a state the invariants allow,
// which no run may reach.
func allowedState(result smt.Result, shows string) string {
	if result.Status != smt.Disproved {
		return ""
	}

	return "a state the loop invariants allow, which a run may not reach: " + renderModel(result.Model, shows)
}

// opaqueMentions describes the unanalysed values an obligation depends on:
// those its goal, value or path mentions, and those a hypothesis relates to
// a constant it depends on, repeated until nothing is added. A disproof can
// rely on any of them.
func (prover *prover) opaqueMentions(current *obligation) []string {
	return prover.opaqueConnected(append([]smt.Term{current.goal, current.term}, current.path...), prover.hypotheses)
}

// opaqueConnected describes the unanalysed values the terms mention directly
// or through the hypotheses.
func (prover *prover) opaqueConnected(terms, hypotheses []smt.Term) []string {
	connected := connectedConstants(terms, hypotheses)

	var unknown []string

	for _, opaque := range prover.opaque {
		if connected[opaque.name] {
			unknown = append(unknown, opaque.what)
		}
	}

	return unknown
}

// mentions reports whether term contains the constant name as a whole
// symbol: variable1 is not mentioned by variable12.
func mentions(term smt.Term, name string) bool {
	return slices.Contains(strings.FieldsFunc(term.Text, isSymbolSeparator), name)
}

// isSymbolSeparator reports whether a character ends an SMT-LIB2 symbol.
func isSymbolSeparator(character rune) bool {
	return unicode.IsSpace(character) || character == '(' || character == ')'
}

// absentLabel labels whether the value of an obligation is undefined in
// the observed values; it is not a name of the program.
const absentLabel = "\x00undefined"

// observedFor is what the counterexample of an obligation shows: the
// observed values, the value of the obligation, and whether it is undefined.
func observedFor(observe []smt.Observed, current *obligation) []smt.Observed {
	observed := slices.Clone(observe)
	if !current.hidden {
		observed = append(observed, smt.Observed{Label: current.shows, Term: current.term})
	}

	if current.absent != nil {
		observed = append(observed, smt.Observed{Label: absentLabel, Term: *current.absent})
	}

	return observed
}

// renderModel renders the observed values, then "=> <shows> <value>", or
// "=> <shows> undefined" when the value is undefined.
func renderModel(values []smt.Value, shows string) string {
	parts := make([]string, emptyLength, len(values))
	result := ""
	undefined := false

	for _, observed := range values {
		switch observed.Label {
		case shows:
			result = " => " + shows + " " + observed.Text
		case absentLabel:
			undefined = observed.Text == trueText
		default:
			parts = append(parts, observed.Label+" = "+observed.Text)
		}
	}

	if undefined {
		result = " => " + shows + " undefined"
	}

	return strings.TrimPrefix(strings.Join(parts, ", ")+result, " ")
}

func suggestionForUnknown(reason string) string {
	if strings.Contains(reason, "rlimit") {
		return "simplify the expression, split it into smaller functions with contracts, or raise the \"rlimit\" option"
	}

	return "simplify the expression (nonlinear floating-point arithmetic is hard for the solver)"
}
