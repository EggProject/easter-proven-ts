package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// callsOutside reports whether a call runs a function that is not part of the
// project and not of the standard library.
func (analyzer *Analyzer) callsOutside(node *shimast.Node) bool {
	if analyzer.declaredInStandardLibrary(node) || calleeOf(node).Kind == shimast.KindSuperKeyword {
		return false
	}

	declaration := analyzer.projectCallee(node)

	return declaration == nil || declaration.Kind == shimast.KindFunctionDeclaration && declaration.Body() == nil
}

// behind gives the type of a value to a function that marks its methods. Where
// it is any, unknown or a type parameter, the object behind it is looked for in
// the code that made it. When it is not found there, it can have any method.
func (analyzer *Analyzer) behind(value *shimast.Node, mark func(current *shimchecker.Type)) {
	value = skipOuter(value)
	current := analyzer.checker.GetTypeAtLocation(value)

	switch {
	case !hidesObject(current):
		mark(current)
	case value.Kind == shimast.KindThisKeyword && !analyzer.hidesType(value):
		// Its type is a type parameter that every object of the class fits.
		mark(analyzer.checker.GetBaseConstraintOfType(current))
	case analyzer.isFreshFromLibrary(value):
	case value.Kind == shimast.KindAwaitExpression:
		analyzer.behind(value.Expression(), mark)
	case value.Kind == shimast.KindIdentifier:
		analyzer.behindName(value, mark)
	default:
		analyzer.effects.members.replaced[anyName] = true
	}
}

// isFreshFromLibrary reports whether an expression is a call of the standard
// library that gets no object of the project, awaited or not: JSON.parse and
// the body of a response make objects without a method of the project.
func (analyzer *Analyzer) isFreshFromLibrary(value *shimast.Node) bool {
	if value.Kind == shimast.KindAwaitExpression {
		value = skipOuter(value.Expression())
	}

	if value.Kind != shimast.KindCallExpression || !analyzer.declaredInStandardLibrary(value) ||
		slices.ContainsFunc(value.Arguments(), analyzer.isReference) {
		return false
	}

	callee := calleeOf(value)

	return callee.Kind == shimast.KindPropertyAccessExpression &&
		analyzer.foreignType(analyzer.checker.GetTypeAtLocation(callee.Expression())) &&
		len(analyzer.typeArguments(analyzer.checker.GetTypeAtLocation(callee.Expression()))) == settings.EmptyLength
}

// behindName does it for a variable: a constant has the value it was
// declared with, and what a catch clause gets is an error.
func (analyzer *Analyzer) behindName(name *shimast.Node, mark func(current *shimchecker.Type)) {
	var declaration *shimast.Node
	if symbol := analyzer.valueSymbol(name); symbol != nil {
		declaration = symbol.ValueDeclaration()
	}

	switch {
	case declaration == nil || declaration.Kind != shimast.KindVariableDeclaration:
		analyzer.effects.members.replaced[anyName] = true
	case declaration.Parent.Kind == shimast.KindCatchClause:
		analyzer.effects.members.givesErrors = true
	case declaration.Parent.Flags&shimast.NodeFlagsConst != noFlags && declaration.Initializer() != nil:
		analyzer.behind(declaration.Initializer(), mark)
	default:
		analyzer.effects.members.replaced[anyName] = true
	}
}

// givenErrors marks the members of the error classes of the project when code
// outside the project gets a value that was caught.
func (analyzer *Analyzer) givenErrors() {
	index := analyzer.effects.members
	if !index.givesErrors {
		return
	}

	for _, class := range index.errorClasses {
		analyzer.crosses(crossing{current: class, outward: true, uncertain: false})
	}
}

// isError reports whether an object of a class can be an error: it has what
// every error has.
func (analyzer *Analyzer) isError(class *shimchecker.Type) bool {
	return analyzer.checker.GetPropertyOfType(class, "message") != nil &&
		analyzer.checker.GetPropertyOfType(class, "stack") != nil
}

// hidesObject reports whether a type does not show which object is behind it.
func hidesObject(current *shimchecker.Type) bool {
	return current == nil || current.Flags()&(shimchecker.TypeFlagsAnyOrUnknown|
		shimchecker.TypeFlagsNonPrimitive|shimchecker.TypeFlagsInstantiableNonPrimitive) != noFlags
}
