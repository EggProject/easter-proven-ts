package analyze

import (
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

// chain evaluates an optional chain. When the value before a ?. is undefined or
// null, the rest of the chain does not run and the whole chain is undefined
// (ECMAScript, Optional Chains), whatever the type of its last part says.
func (prover *prover) chain(node *shimast.Node, evaluate func(node *shimast.Node) value) value {
	outer := prover.chainStops
	prover.chainStops = nil

	result := evaluate(node)
	stops := prover.chainStops
	prover.chainStops = outer

	if len(stops) > settings.EmptyLength && result.isKnown() {
		return result.withAbsent(smt.Or(stops...))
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
		prover.chainStops = append(prover.chainStops, *start.absent)
	}

	if !start.isKnown() {
		label := nodeText(prover.file, node) + " (whether the chain stops at ?.)"
		prover.chainStops = append(prover.chainStops, prover.opaqueValue(smt.Boolean, label).term)
	}
}
