package analyze

import (
	"path/filepath"
	"strconv"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/ts-contracts/plugin/diagnostic"
	"github.com/ts-contracts/plugin/smt"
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
	var target *shimast.Node

	switch node.Kind {
	case shimast.KindBinaryExpression:
		if isAssignmentOperator(node.AsBinaryExpression().OperatorToken.Kind) {
			target = node.AsBinaryExpression().Left
		}
	case shimast.KindPrefixUnaryExpression:
		if operator := node.AsPrefixUnaryExpression().Operator; operator == shimast.KindPlusPlusToken ||
			operator == shimast.KindMinusMinusToken {
			target = node.AsPrefixUnaryExpression().Operand
		}
	case shimast.KindPostfixUnaryExpression:
		target = node.AsPostfixUnaryExpression().Operand
	case shimast.KindForInStatement, shimast.KindForOfStatement:
		target = node.AsForInOrOfStatement().Initializer
	}

	if target == nil {
		return nil
	}

	target = skipOuter(target)
	if target.Kind != shimast.KindIdentifier {
		return nil
	}

	return target
}

// scanScope finds, by name, the bindings that nested functions assign
// (volatile) and the arrays mentioned anywhere other than a read: for...of,
// xs[i] read, xs.length read, or xs.map with a one-parameter callback. Such
// an array could be changed or aliased, so its facts are not kept. Matching
// by name only makes both sets larger, never smaller.
func scanScope(scope *shimast.Node) (volatile, unstable map[string]bool) {
	volatile, unstable = map[string]bool{}, map[string]bool{}
	if scope == nil {
		return volatile, unstable
	}

	var visit func(node *shimast.Node, nested bool)

	visit = func(node *shimast.Node, nested bool) {
		if target := assignmentTarget(node); target != nil && nested {
			volatile[target.Text()] = true
		}

		if node.Kind == shimast.KindIdentifier && !isArrayRead(node) {
			unstable[node.Text()] = true
		}

		node.ForEachChild(func(child *shimast.Node) bool {
			visit(
				child,
				nested || shimast.IsFunctionLike(child) || child.Kind == shimast.KindClassStaticBlockDeclaration,
			)

			return false
		})
	}
	visit(scope, false)

	return volatile, unstable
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
		return parent.Expression() == identifier && assignmentTarget(parent.Parent) == nil && !isWriteTarget(parent)
	case shimast.KindPropertyAccessExpression:
		if parent.Expression() != identifier || isWriteTarget(parent) {
			return false
		}

		switch parent.AsPropertyAccessExpression().Name().Text() {
		case "length":
			return true
		case "map":
			call := parent.Parent
			if call == nil || call.Kind != shimast.KindCallExpression || call.Expression() != parent ||
				len(call.Arguments()) != 1 {
				return false
			}

			callback := skipOuter(call.Arguments()[0])

			return (callback.Kind == shimast.KindArrowFunction || callback.Kind == shimast.KindFunctionExpression) &&
				len(callback.Parameters()) <= 1
		}
	}

	return false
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
	}

	return false
}

// parseNumericLiteral reads a JavaScript numeric literal exactly as the
// engine does (decimal, exponent, hex, octal, binary, separators).
func parseNumericLiteral(text string) (float64, error) {
	digits := strings.ReplaceAll(text, "_", "")

	lower := strings.ToLower(digits)
	for _, prefix := range []struct {
		text string
		base int
	}{{"0x", 16}, {"0o", 8}, {"0b", 2}} {
		if strings.HasPrefix(lower, prefix.text) {
			parsed, parseError := strconv.ParseUint(digits[2:], prefix.base, 64)
			if parseError != nil {
				return 0, parseError
			}

			return float64(parsed), nil
		}
	}

	return strconv.ParseFloat(digits, 64)
}

// finish runs the solver on every obligation and reports CP100 or CP200.
func (analyzer *Analyzer) finish(prover *prover) {
	for _, current := range prover.obligations {
		analyzer.decide(prover, current)
	}
}

func (analyzer *Analyzer) decide(prover *prover, current obligation) {
	location := analyzer.location(prover.file, current.node)
	condition := current.condition.Label()
	hypotheses := append(append([]smt.Term{}, prover.hypotheses...), current.path...)
	observe := append(
		append([]smt.Observed{}, prover.observe...),
		smt.Observed{Label: current.shows, Term: current.term},
	)
	unproven := func(reason, candidate, suggestion string) {
		analyzer.report(prover.file, current.node, diagnostic.Unproven, diagnostic.UnprovenReport{
			Location: location, Function: prover.name, Obligation: current.what, Condition: condition,
			Hypotheses: prover.hypothesisText, Reason: reason, Candidate: candidate, Suggestion: suggestion,
		}.Format())
	}

	result, solveError := analyzer.solver.Check(
		smt.Query{
			Declarations: prover.declarations,
			Hypotheses:   hypotheses,
			Goal:         smt.ApplyPredicate(current.condition.Predicate, current.term),
			Observe:      observe,
		},
	)
	if solveError != nil {
		unproven("the solver failed: "+solveError.Error(), "", "check the z3 installation (see the z3Path option)")

		return
	}

	switch result.Status {
	case smt.Proved:
		analyzer.statistics.proved++
	case smt.Unknown:
		unproven("z3 answered unknown: "+result.Reason, "", suggestionForUnknown(result.Reason))
	case smt.Disproved:
		counterexample := renderModel(result.Model, current.shows)

		var unknown []string

		for _, opaque := range prover.opaque {
			if strings.Contains(current.term.Text, opaque.name) || pathMentions(current.path, opaque.name) {
				unknown = append(unknown, opaque.what)
			}
		}

		if len(unknown) > 0 {
			unproven(
				"the proof depends on values the prover does not analyse: "+strings.Join(unknown, ", "),
				counterexample,
				"guard the value before using it, for example with a comparison that throws or falls back",
			)

			return
		}

		analyzer.report(prover.file, current.node, diagnostic.Disproved, diagnostic.DisprovedReport{
			Location: location, Function: prover.name, Obligation: current.what, Condition: condition,
			Hypotheses: prover.hypothesisText, Counterexample: counterexample,
		}.Format())
	}
}

func pathMentions(path []smt.Term, name string) bool {
	for _, term := range path {
		if strings.Contains(term.Text, name) {
			return true
		}
	}

	return false
}

// renderModel renders the observed values, then "=> <shows> <value>".
func renderModel(values []smt.Value, shows string) string {
	parts := make([]string, 0, len(values))
	result := ""

	for _, observed := range values {
		if observed.Label == shows {
			result = " => " + shows + " " + observed.Text

			continue
		}

		parts = append(parts, observed.Label+" = "+observed.Text)
	}

	return strings.TrimPrefix(strings.Join(parts, ", ")+result, " ")
}

func suggestionForUnknown(reason string) string {
	if strings.Contains(reason, "rlimit") {
		return "simplify the expression, split it into smaller functions with contracts, or raise the \"rlimit\" option"
	}

	return "simplify the expression (nonlinear floating-point arithmetic is hard for the solver)"
}
