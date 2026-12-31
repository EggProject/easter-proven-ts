package analyze

import (
	"slices"
	"strconv"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// This file says where code can run that no call shows, for the proof that a loop and
// a function end. The ownership rules ask another question, whether such code changes
// something (disturbance): a getter that only calls itself changes nothing, and never
// ends. The forms themselves come from the one list of implicitForms.

// runsUnknownCode reports whether a node runs code that the search for what gets
// larger does not follow, or removes a field.
func runsUnknownCode(node *shimast.Node) bool {
	switch node.Kind {
	case shimast.KindDeleteExpression, shimast.KindNewExpression, shimast.KindTaggedTemplateExpression,
		shimast.KindAwaitExpression, shimast.KindYieldExpression, shimast.KindJsxOpeningElement,
		shimast.KindJsxSelfClosingElement:
		return true
	case shimast.KindVariableDeclarationList:
		return node.Flags&shimast.NodeFlagsUsing != noFlags
	case shimast.KindForOfStatement:
		return isForAwait(node)
	default:
		return false
	}
}

// runsIterator reports whether a node takes the elements of a value that is no
// array and no text.
func (analyzer *Analyzer) runsIterator(node *shimast.Node) bool {
	if node.Kind == shimast.KindArrayBindingPattern {
		return !analyzer.iteratesPlainly(node)
	}

	return slices.ContainsFunc(analyzer.implicitRuns(node), func(run implicitRun) bool {
		return run.act == stepsThrough && !analyzer.iteratesPlainly(run.value)
	})
}

// iteratesPlainly reports whether taking the elements of a value runs no code of
// the project: it is an array or a text.
func (analyzer *Analyzer) iteratesPlainly(node *shimast.Node) bool {
	return analyzer.givesElementsPlainly(analyzer.checker.GetTypeAtLocation(node))
}

// givesElementsPlainly is iteratesPlainly for the type of a value.
func (analyzer *Analyzer) givesElementsPlainly(current *shimchecker.Type) bool {
	return current != nil && all(analyzer.unionParts(current), func(part *shimchecker.Type) bool {
		return analyzer.isArrayLike(part) || part.Flags()&shimchecker.TypeFlagsStringLike != noFlags
	})
}

// isAlwaysList reports whether a type is an array or a tuple, or a union of nothing but such
// types, as [Tree, Tree] | [].
func (analyzer *Analyzer) isAlwaysList(current *shimchecker.Type) bool {
	return current != nil && all(analyzer.unionParts(current), analyzer.isArrayLike)
}

// runsConversion reports whether a node can run the code of an object: it converts
// one to a number, a text or a key, tests one with instanceof, or takes one apart
// with the pattern of an assignment.
func (analyzer *Analyzer) runsConversion(node *shimast.Node) bool {
	return analyzer.takesApart(node) ||
		slices.ContainsFunc(analyzer.implicitRuns(node), func(run implicitRun) bool {
			return run.act == testsInstance || run.act == converts && analyzer.canBeObject(run.value)
		})
}

// takesApart reports whether a pattern that an assignment or the head of a loop writes runs the
// iterator or an accessor of a value, at any depth of the pattern.
func (analyzer *Analyzer) takesApart(node *shimast.Node) bool {
	isLoopHead := node.Kind == shimast.KindForOfStatement || node.Kind == shimast.KindForInStatement
	if !isPlainAssignment(node) && !isLoopHead {
		return false
	}

	target := skipOuter(assignedExpression(node))
	runs := func(part *shimast.Node) bool {
		return isPatternLiteral(part) && isAssignmentTarget(part) && analyzer.runsInPattern(part)
	}

	return runs(target) || hasPart(target, runs)
}

// runsInPattern reports whether a part of the pattern of an assignment runs the iterator or an
// accessor of the value that it takes apart. A value whose type is not known can have both.
func (analyzer *Analyzer) runsInPattern(pattern *shimast.Node) bool {
	pattern = skipOuter(pattern)
	taken := analyzer.takenTypes(pattern)

	return len(taken) == settings.EmptyLength || slices.ContainsFunc(taken, func(current *shimchecker.Type) bool {
		if current != nil && current.Flags()&shimchecker.TypeFlagsNever != noFlags {
			return false
		}

		if pattern.Kind == shimast.KindArrayLiteralExpression {
			return !analyzer.givesElementsPlainly(current)
		}

		return analyzer.hasAccessor(current)
	})
}

// takenTypes are the types of the values that a part of the pattern of an assignment takes
// apart: the one that stands there, and the default for undefined. A type that is not known is nil.
func (analyzer *Analyzer) takenTypes(pattern *shimast.Node) []*shimchecker.Type {
	pattern = withOuter(pattern)
	parent := pattern.Parent

	switch parent.Kind {
	case shimast.KindBinaryExpression:
		value := parent.AsBinaryExpression().Right
		given := analyzer.checker.GetTypeAtLocation(skipOuter(value))

		if !isDefaultValue(value) {
			return []*shimchecker.Type{given}
		}

		return append(analyzer.takenTypes(parent), given)
	case shimast.KindForOfStatement:
		read := analyzer.checker.GetTypeAtLocation(skipOuter(parent.Expression()))

		return []*shimchecker.Type{analyzer.listElementType(read)}
	case shimast.KindForInStatement:
		return []*shimchecker.Type{analyzer.checker.GetStringType()}
	case shimast.KindPropertyAssignment:
		return analyzer.propertyTypes(parent)
	case shimast.KindArrayLiteralExpression:
		return analyzer.elementTypes(parent, pattern)
	case shimast.KindSpreadElement:
		// The rest of the elements is a new array.
		return analyzer.partTypes(parent.Parent, func(outer *shimchecker.Type) *shimchecker.Type { return outer })
	default:
		return nil
	}
}

// propertyTypes is takenTypes for the value of a property.
func (analyzer *Analyzer) propertyTypes(property *shimast.Node) []*shimchecker.Type {
	name, isKnown := analyzer.nameWritten(property.Name())

	return analyzer.partTypes(property.Parent, func(outer *shimchecker.Type) *shimchecker.Type {
		if !isKnown {
			return nil
		}

		return shimchecker.Checker_getTypeOfPropertyOfType(analyzer.checker, outer, name)
	})
}

// elementTypes is takenTypes for an element of a pattern in brackets.
func (analyzer *Analyzer) elementTypes(whole, pattern *shimast.Node) []*shimchecker.Type {
	position := strconv.Itoa(slices.Index(whole.Elements(), pattern))

	return analyzer.partTypes(whole, func(outer *shimchecker.Type) *shimchecker.Type {
		if own := shimchecker.Checker_getTypeOfPropertyOfType(analyzer.checker, outer, position); own != nil {
			return own
		}

		return analyzer.listElementType(outer)
	})
}

// partTypes are the types that a part of a pattern takes out of each type of the whole one.
func (analyzer *Analyzer) partTypes(
	whole *shimast.Node, partOf func(outer *shimchecker.Type) *shimchecker.Type,
) []*shimchecker.Type {
	var found []*shimchecker.Type

	for _, outer := range analyzer.takenTypes(whole) {
		if outer == nil {
			found = append(found, nil)
		} else {
			found = append(found, analyzer.withoutAbsence(partOf(outer)))
		}
	}

	return found
}

// withoutAbsence is a type without undefined and null, which stop a pattern with an error, or nil.
func (analyzer *Analyzer) withoutAbsence(current *shimchecker.Type) *shimchecker.Type {
	if current == nil {
		return nil
	}

	return analyzer.checker.GetNonNullableType(current)
}

// listElementType is the type of the elements of a list, or nil for every other value.
func (analyzer *Analyzer) listElementType(list *shimchecker.Type) *shimchecker.Type {
	if !analyzer.isAlwaysList(list) {
		return nil
	}

	return analyzer.checker.GetIndexTypeOfType(list, analyzer.checker.GetNumberType())
}

// hasAccessor reports whether an object has a getter or a setter, or can have
// one: its type is not known.
func (analyzer *Analyzer) hasAccessor(current *shimchecker.Type) bool {
	if saysNothing(current) {
		return true
	}

	return !analyzer.isArrayLike(current) &&
		slices.ContainsFunc(analyzer.checker.GetPropertiesOfType(current), func(property *shimast.Symbol) bool {
			return property.Flags()&shimast.SymbolFlagsAccessor != noFlags
		})
}

// isPrimitive reports whether an expression is never an object: converting an
// object to a number or a text runs its methods.
func (analyzer *Analyzer) isPrimitive(expression *shimast.Node) bool {
	return isPrimitiveType(analyzer.checker.GetTypeAtLocation(expression))
}

func isPrimitiveType(current *shimchecker.Type) bool {
	switch {
	case current == nil:
		return false
	case current.Flags()&shimchecker.TypeFlagsUnion != noFlags:
		return all(current.Types(), isPrimitiveType)
	default:
		return current.Flags()&primitiveFlags != noFlags
	}
}

// calledFunction is the function of the project that a call runs, or nil when
// another one could run.
func (analyzer *Analyzer) calledFunction(call, callee *shimast.Node) *shimast.Node {
	if call.Kind != shimast.KindCallExpression || callee.Kind != shimast.KindIdentifier {
		return nil
	}

	symbol := analyzer.checker.GetSymbolAtLocation(callee)
	if symbol == nil {
		return nil
	}

	return analyzer.functionOfSymbol(symbol)
}

// withOuter returns the outermost of the parentheses and assertions around a
// node, or the node itself: skipOuter leads back to the node.
func withOuter(node *shimast.Node) *shimast.Node {
	for node.Parent != nil && skipOuter(node.Parent) != node.Parent {
		node = node.Parent
	}

	return node
}

// isWriteTarget reports whether node is written by an assignment, ++, --, a
// for...in, a for...of or delete, also as a pattern or a part of one.
func isWriteTarget(node *shimast.Node) bool {
	node = withOuter(node)

	parent := node.Parent
	if parent == nil {
		return false
	}

	if parent.Kind == shimast.KindShorthandPropertyAssignment {
		return parent.Name() == node && isAssignmentTarget(parent.Parent)
	}

	return parent.Kind == shimast.KindDeleteExpression || assignedExpression(parent) == node ||
		isPatternPart(node, parent) && isWriteTarget(parent)
}
