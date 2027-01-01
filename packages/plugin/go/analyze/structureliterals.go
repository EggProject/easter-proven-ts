package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// A constant such as sides in const sides = { left: tree.left } has the fields of its literal for as long
// as the program only reads them there and gives the object to nothing that can write it. Each field is
// then as a variable of its own, as compilers take such an object apart (scalar replacement,
// https://oberon.ssw.jku.at/Research/Papers/Stadler14/Stadler2014-CGO-PEA.pdf).

// literalOf is the literal that an expression is, or that made the object of the constant that it names, or
// nil.
func (found *structures) literalOf(object *shimast.Node) *shimast.Node {
	object = skipOuter(object)

	switch object.Kind {
	case shimast.KindObjectLiteralExpression:
		return object
	case shimast.KindIdentifier:
		return found.literalOfConstant(found.analyzer.valueSymbol(object))
	default:
		return nil
	}
}

func (found *structures) literalOfConstant(symbol *shimast.Symbol) *shimast.Node {
	if !isDeclaredOnce(symbol) {
		return nil
	}

	declaration := symbol.ValueDeclaration()
	if declaration.Kind != shimast.KindVariableDeclaration || declaration.Initializer() == nil ||
		skipOuter(declaration.Initializer()).Kind != shimast.KindObjectLiteralExpression ||
		!isBlockVariable(declaration) || outerFunction(declaration) == nil {
		return nil
	}

	if known, isKnown := found.literals[symbol]; isKnown {
		return known
	}

	// A constant that names itself in its literal is not followed.
	found.literals[symbol] = nil

	if !found.getsOtherValues(symbol) && found.analyzer.everyMention(symbol, found.leavesFields) {
		found.literals[symbol] = skipOuter(declaration.Initializer())
	}

	return found.literals[symbol]
}

// leavesFields reports whether a place that names an object only reads its fields, and gives the object to
// nothing else.
func (found *structures) leavesFields(mention *shimast.Node) bool {
	node := withOuter(mention)

	switch parent := node.Parent; {
	case parent.Kind == shimast.KindVariableDeclaration:
		return parent.Name() == node
	case parent.Kind == shimast.KindSpreadAssignment:
		return !isAssignmentTarget(parent.Parent)
	case isMemberRead(parent) && parent.Expression() == node:
		return onlyReads(parent)
	case parent.Kind == shimast.KindCallExpression && parent.Expression() != node:
		return found.readsValuesOf(parent) || found.takesApart(parent, node)
	default:
		return false
	}
}

// onlyReads reports whether an access gives the value of a field, and neither writes, deletes nor calls it.
func onlyReads(access *shimast.Node) bool {
	return !isWriteTarget(access) && callOf(access) == nil &&
		withOuter(access).Parent.Kind != shimast.KindDeleteExpression
}

// readsValuesOf reports whether a call is Object.values, Object.entries or Object.keys with one object.
func (found *structures) readsValuesOf(call *shimast.Node) bool {
	callee := skipOuter(call.Expression())

	return callee.Kind == shimast.KindPropertyAccessExpression && len(call.Arguments()) == singleArgument &&
		found.isLibraryObject(callee.Expression(), objectTypeName) &&
		slices.Contains([]string{valuesMethod, entriesMethod, keysMethod}, callee.Name().Text())
}

// takesApart reports whether each function that a call runs has a pattern in the place of an argument: it
// reads the fields when it starts, and has no name for the object.
func (found *structures) takesApart(call, argument *shimast.Node) bool {
	runs := found.edges.runsAt(call)

	return areKnown(runs) && len(runs) > settings.EmptyLength && !slices.ContainsFunc(runs, func(run graphRun) bool {
		parameter := found.analyzer.parameterGiven(call, run.code, argument)

		return parameter == nil || takesOtherValues(parameter) || mentionsArguments(run.code) ||
			parameter.Name().Kind != shimast.KindObjectBindingPattern
	})
}
