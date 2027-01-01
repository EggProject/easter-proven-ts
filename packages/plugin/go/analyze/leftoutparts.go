package analyze

import (
	"slices"
	"strconv"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// maybeLeftOut is what a pattern gives to a target: undefined when no default stands in for a part
// that only an index signature or the type of a list gives.
func (prover *prover) maybeLeftOut(target *shimast.Node, taken value, label string) value {
	part := partOfPattern(target)
	if part == nil || hasDefault(part) {
		return taken
	}

	checker := prover.analyzer.checker

	source := prover.takenFrom(part.Parent)
	if source != nil && isUntyped(source) {
		return taken
	}

	name, known := prover.takenName(part)
	if known && source != nil && checker.GetPropertyOfType(source, name) != nil {
		return taken
	}

	return taken.withAbsent(prover.opaqueValue(smt.Boolean, label+absentSuffix).term)
}

// takenName is the name of the member that a part of a pattern takes, or false for a computed one.
func (prover *prover) takenName(part *shimast.Node) (string, bool) {
	if part.Parent.Kind == shimast.KindArrayBindingPattern || part.Parent.Kind == shimast.KindArrayLiteralExpression {
		return strconv.Itoa(slices.Index(part.Parent.Elements(), part)), true
	}

	return prover.analyzer.propertyName(keyOfPart(part))
}

// takenFrom is the type of the value that a destructuring pattern takes apart, or nil when the
// pattern does not show it: TypeScript gives an assignment pattern the type of its own targets.
func (prover *prover) takenFrom(pattern *shimast.Node) *shimchecker.Type {
	checker := prover.analyzer.checker
	if isPattern(pattern) {
		return checker.GetTypeAtLocation(pattern)
	}

	switch parent := outside(pattern).Parent; parent.Kind {
	case shimast.KindBinaryExpression:
		if !inAssignmentPattern(parent) {
			return checker.GetTypeAtLocation(parent.AsBinaryExpression().Right)
		}
	case shimast.KindForOfStatement:
		if !isForAwait(parent) {
			return shimchecker.Checker_getSynchronousIterationYieldType(
				checker, checker.GetTypeAtLocation(parent.Expression()))
		}
	case shimast.KindPropertyAssignment:
		name, _ := prover.analyzer.propertyName(parent.Name())

		return prover.memberTaken(parent.Parent, name)
	case shimast.KindArrayLiteralExpression:
		return prover.memberTaken(parent, strconv.Itoa(slices.Index(parent.Elements(), outside(pattern))))
	default:
	}

	return nil
}

// memberTaken is the type of a member of the value that an assignment pattern takes apart, or nil.
func (prover *prover) memberTaken(pattern *shimast.Node, name string) *shimchecker.Type {
	checker := prover.analyzer.checker

	source := prover.takenFrom(pattern)
	if source == nil || isUntyped(source) {
		return source
	}

	if member := checker.GetPropertyOfType(source, name); member != nil {
		return checker.GetTypeOfSymbol(member)
	}

	return nil
}

// isPatternTarget reports whether a destructuring pattern gives a node its value.
func isPatternTarget(node *shimast.Node) bool {
	return node.Parent.Kind == shimast.KindBindingElement || inAssignmentPattern(node)
}

// partOfPattern is the part of a destructuring pattern that gives a target its value, or nil for a
// rest element, which always gets one.
func partOfPattern(target *shimast.Node) *shimast.Node {
	target = outside(target)

	switch parent := target.Parent; parent.Kind {
	case shimast.KindBindingElement:
		if parent.AsBindingElement().DotDotDotToken != nil {
			return nil
		}

		return parent
	case shimast.KindPropertyAssignment, shimast.KindShorthandPropertyAssignment, shimast.KindBinaryExpression:
		return parent
	case shimast.KindArrayLiteralExpression:
		return target
	default:
		return nil
	}
}

// hasDefault reports whether a part of a pattern has a value for undefined.
func hasDefault(part *shimast.Node) bool {
	switch part.Kind {
	case shimast.KindBindingElement:
		return part.Initializer() != nil
	case shimast.KindShorthandPropertyAssignment:
		return part.AsShorthandPropertyAssignment().ObjectAssignmentInitializer != nil
	default:
		return part.Kind == shimast.KindBinaryExpression
	}
}
