package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// isChainStart reports whether a property access, an element access or a call
// is written with ?. itself.
func isChainStart(node *shimast.Node) bool {
	switch node.Kind {
	case shimast.KindPropertyAccessExpression:
		return node.AsPropertyAccessExpression().QuestionDotToken != nil
	case shimast.KindElementAccessExpression:
		return node.AsElementAccessExpression().QuestionDotToken != nil
	case shimast.KindCallExpression:
		return node.AsCallExpression().QuestionDotToken != nil
	default:
		return false
	}
}

// isInChain reports whether a node is behind a ?. in the same chain, or has one.
func isInChain(node *shimast.Node) bool {
	return node.Flags&shimast.NodeFlagsOptionalChain != noFlags
}

// isWholeChain reports whether a node is an optional chain up to its last
// property, element or call, or up to the next ?. of it.
func isWholeChain(node *shimast.Node) bool {
	if !isInChain(node) {
		return false
	}

	for node.Parent.Kind == shimast.KindNonNullExpression && isInChain(node.Parent) {
		node = node.Parent
	}

	parent := node.Parent

	return !isInChain(parent) || isChainStart(parent) || parent.Expression() != node
}

// chainStop is a ?. at which a chain can end.
type chainStop struct {
	// before is what holds when it ends there: nothing behind the ?. ran.
	before pathEnd
	// condition says when it ends there: the value before the ?. is undefined or null.
	condition smt.Term
}

// chain evaluates an optional chain. When the value before a ?. is undefined or
// null, the rest of the chain does not run and the whole chain is undefined
// (ECMAScript, Optional Chains), whatever the type of its last part says. So what
// the rest assigns is assigned only in the other case.
func (prover *prover) chain(node *shimast.Node, evaluate func(node *shimast.Node) value) value {
	outer, path := prover.chainStops, prover.path
	prover.chainStops = nil

	result := evaluate(node)
	stops := prover.chainStops
	prover.chainStops, prover.path = outer, path

	conditions := make([]smt.Term, settings.EmptyLength, len(stops))

	for _, stop := range slices.Backward(stops) {
		prover.joinPaths(smt.Not(stop.condition), prover.here(), stop.before)
		conditions = append(conditions, stop.condition)
	}

	if len(stops) > settings.EmptyLength && prover.analyzer.canHideMissing(node) {
		result.term.Mark |= hiddenMark
	}

	if len(stops) > settings.EmptyLength && result.isKnown() {
		return result.withAbsent(smt.Or(conditions...))
	}

	return result
}

// recordChainStart records when a chain stops at the ?. of a node, whose value
// before the ?. is start.
func (prover *prover) recordChainStart(node *shimast.Node, start value) {
	if !isChainStart(node) {
		return
	}

	if start.mayBeAbsent() {
		prover.stopChain(*start.absent)
		prover.path = appendTerm(prover.path, smt.Not(*start.absent))
	}

	if !start.isKnown() {
		// The rest is proven for both cases: an unknown condition would make each disproof doubtful.
		label := nodeText(prover.file, node) + " (whether the chain stops at ?.)"
		prover.stopChain(prover.opaqueValue(smt.Boolean, label).term)
	}
}

// stopChain records that the chain ends here under a condition, and goes on with the case in
// which it does not.
func (prover *prover) stopChain(condition smt.Term) {
	prover.chainStops = append(prover.chainStops, chainStop{before: prover.branching(), condition: condition})
}

// canHideMissing reports whether a chain calls a function without a check of its own where undefined also says
// that the chain ended: the check at the call (checkGivenResult) cannot tell the two apart.
func (analyzer *Analyzer) canHideMissing(node *shimast.Node) bool {
	for node = skipOuter(node); isInChain(node); node = skipOuter(node.Expression()) {
		if analyzer.givenResult(node) != nil {
			return true
		}
	}

	return false
}
