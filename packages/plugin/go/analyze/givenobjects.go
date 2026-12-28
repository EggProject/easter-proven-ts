package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
)

// An object the function gives away can be changed through every type that it
// has there. The questions here find the variables whose objects can not be in
// it, so that their facts stay.

// isMadeAfter reports whether an expression is a constant that holds only the literal
// it is declared with, and the function that declares it has got the object of the
// variable, a parameter, before that. The literal then is another object, and none of
// its fields can lead to the first one, because only its own fields are used.
func (analyzer *Analyzer) isMadeAfter(source *shimast.Node, symbol *shimast.Symbol) bool {
	source = skipOuter(source)
	if source.Kind != shimast.KindIdentifier || !isParameter(symbol) {
		return false
	}

	made := analyzer.valueSymbol(source)
	literal := constantInitializer(made)
	got := functionAround(symbol.ValueDeclaration())

	return literal != nil && got != nil && within(literal, got) && analyzer.holdsNoOther(skipOuter(literal)) &&
		!analyzer.assignedAnywhere(got)[symbol.Name()] && analyzer.holdsOneObject(analyzer.bindingType(made)) &&
		analyzer.onlyItsFields(got, made)
}

// holdsNoOther reports whether an expression is an object literal with no other object
// in it. Its fields are read, because an assertion, a computed name or a spread can put
// one there that the type of the literal does not show.
func (analyzer *Analyzer) holdsNoOther(expression *shimast.Node) bool {
	return expression.Kind == shimast.KindObjectLiteralExpression &&
		!slices.ContainsFunc(expression.Properties(), func(property *shimast.Node) bool {
			return property.Kind != shimast.KindPropertyAssignment || analyzer.isReference(property.Initializer())
		})
}

// onlyItsFields reports whether code names a constant, after its declaration, only to
// read or write a field that its type shows. Behind an assertion, in a call and under
// another name it can get a field that holds another object.
func (analyzer *Analyzer) onlyItsFields(code *shimast.Node, constant *shimast.Symbol) bool {
	if code.Kind == shimast.KindIdentifier && code.Text() == constant.Name() &&
		code.Parent != constant.ValueDeclaration() && analyzer.valueSymbol(code) == constant {
		return code.Parent.Kind == shimast.KindPropertyAccessExpression
	}

	// ForEachChild stops at the first other use.
	return !code.ForEachChild(func(child *shimast.Node) bool { return !analyzer.onlyItsFields(child, constant) })
}

func (analyzer *Analyzer) holdsOneObject(declared *shape) bool {
	return declared != nil && declared.kind == shapeObject && len(analyzer.objectsIn(declared)) == singleMember
}

// reportsGiven reports whether a variable holds an object with no object inside
// that an expression can only be, or reach, when it was given away: the
// ownership rules report the next use of the variable then. The expression names
// an object that the function makes of a class of the project, or, for a variable
// that is declared with a literal, an object from outside the function.
func (prover *prover) reportsGiven(source *shimast.Node, symbol *shimast.Symbol, own *shape) bool {
	if symbol == nil || len(prover.analyzer.objectsIn(own)) != singleMember {
		return false
	}

	literal := prover.holdsLiteral(symbol)

	return literal && prover.isFromOutside(source) || prover.analyzer.isMadeAfter(source, symbol) ||
		(literal || isParameter(symbol)) && prover.namesNewObject(source)
}

// isFromOutside reports whether an expression names an object that exists
// outside the function being proven, or reads a member of one.
func (prover *prover) isFromOutside(expression *shimast.Node) bool {
	expression = containerRead(expression)
	if expression.Kind != shimast.KindIdentifier || expression.Text() == argumentsName {
		return false
	}

	symbol := prover.analyzer.valueSymbol(expression)

	return symbol == nil || symbol.ValueDeclaration() == nil || !within(symbol.ValueDeclaration(), prover.scope)
}

// holdsLiteral reports whether a variable is declared with an object literal and gets
// no object that exists somewhere else.
func (prover *prover) holdsLiteral(symbol *shimast.Symbol) bool {
	declaration := symbol.ValueDeclaration()

	return declaration != nil && declaration.Kind == shimast.KindVariableDeclaration &&
		declaration.Initializer() != nil &&
		skipOuter(declaration.Initializer()).Kind == shimast.KindObjectLiteralExpression &&
		(isConstant(symbol) || !prover.getsAnother(symbol))
}

// getsAnother reports whether something assigns a variable after its declaration. One
// that the function captured can also be assigned by the function around it, or by
// another one there; a new literal is no object that something else holds.
func (prover *prover) getsAnother(symbol *shimast.Symbol) bool {
	name, declaration := symbol.Name(), symbol.ValueDeclaration()

	around := functionAround(declaration)
	if around != nil && !within(declaration, prover.scope) {
		return prover.analyzer.assignedAnywhere(around)[name] && prover.analyzer.getsKnownObject(around, symbol)
	}

	return prover.volatile[name] || prover.analyzer.assignedNames(prover.scope)[name]
}

// getsKnownObject reports whether code assigns a variable anything but a new literal.
func (analyzer *Analyzer) getsKnownObject(code *shimast.Node, symbol *shimast.Symbol) bool {
	return isRedeclaration(code) && code.Symbol() == symbol ||
		analyzer.assigns(code, symbol) && !assignsLiteral(code) ||
		code.ForEachChild(func(child *shimast.Node) bool { return analyzer.getsKnownObject(child, symbol) })
}

// assigns reports whether a node itself assigns a variable, also through a pattern.
func (analyzer *Analyzer) assigns(node *shimast.Node, symbol *shimast.Symbol) bool {
	assigned := assignedExpression(node)
	if assigned == nil {
		return false
	}

	found := false

	forEachTarget(assigned, func(target *shimast.Node) {
		found = found || target.Kind == shimast.KindIdentifier && target.Text() == symbol.Name() &&
			analyzer.valueSymbol(target) == symbol
	})

	return found
}

// assignsLiteral reports whether an assignment gives one name an object literal, and
// nothing else: the value of the assignment is that object, too.
func assignsLiteral(node *shimast.Node) bool {
	if node.Kind != shimast.KindBinaryExpression || node.Parent.Kind != shimast.KindExpressionStatement {
		return false
	}

	binary := node.AsBinaryExpression()

	return skipOuter(binary.Left).Kind == shimast.KindIdentifier &&
		skipOuter(binary.Right).Kind == shimast.KindObjectLiteralExpression
}

func isParameter(symbol *shimast.Symbol) bool {
	return symbol.ValueDeclaration() != nil && symbol.ValueDeclaration().Kind == shimast.KindParameter
}

// namesNewObject reports whether an expression is a new object of a class of the
// project, or a constant that is declared with one and that the function stores
// nothing in by itself: only a function that gets the object can.
func (prover *prover) namesNewObject(expression *shimast.Node) bool {
	expression = skipOuter(expression)
	if expression.Kind == shimast.KindIdentifier {
		symbol := prover.analyzer.valueSymbol(expression)

		initializer := constantInitializer(symbol)
		if initializer == nil || !prover.onlyGiven(symbol, map[*shimast.Symbol]bool{}) {
			return false
		}

		expression = skipOuter(initializer)
	}

	return expression.Kind == shimast.KindNewExpression &&
		prover.analyzer.classType(prover.analyzer.valueSymbol(skipOuter(expression.Expression()))) != nil
}

// onlyGiven reports whether every place of the function that names a constant
// calls a method of it or gives it away.
func (prover *prover) onlyGiven(symbol *shimast.Symbol, seen map[*shimast.Symbol]bool) bool {
	if seen[symbol] {
		return false
	}

	seen[symbol] = true

	var gives func(node *shimast.Node) bool

	gives = func(node *shimast.Node) bool {
		if node.Kind == shimast.KindIdentifier && node.Text() == symbol.Name() &&
			prover.analyzer.valueSymbol(node) == symbol {
			return node.Parent == symbol.ValueDeclaration() || prover.givesAway(node, seen)
		}

		// ForEachChild stops at the first place that does something else.
		return !node.ForEachChild(func(child *shimast.Node) bool { return !gives(child) })
	}

	return gives(prover.scope)
}

// givesAway reports whether a name stands before a method that is called, in an
// argument of a call that can store nothing else in the object, or on the right
// of a write to an object from outside the function.
func (prover *prover) givesAway(name *shimast.Node, seen map[*shimast.Symbol]bool) bool {
	place := outerParent(name)
	if isMemberAccess(place.parent) {
		return prover.callsMethod(place, seen)
	}

	for isLiteralAround(place.parent) {
		place = outerParent(place.parent)
	}

	switch place.parent.Kind {
	case shimast.KindCallExpression, shimast.KindNewExpression:
		return prover.losesResult(place.parent, seen) && prover.storesNoOther(place.parent)
	case shimast.KindBinaryExpression:
		write := place.parent.AsBinaryExpression()

		return write.OperatorToken.Kind == shimast.KindEqualsToken && write.Right == place.child &&
			prover.isFromOutside(write.Left)
	default:
		return false
	}
}

// callsMethod reports whether a name stands before a method that is called.
func (prover *prover) callsMethod(place placement, seen map[*shimast.Symbol]bool) bool {
	return place.parent.Expression() == place.child && isCallee(place.parent) &&
		prover.losesResult(outerParent(place.parent).parent, seen)
}

// losesResult reports whether nothing is stored in an object that a call gives,
// which can be one of its arguments: it gives none, nobody uses it, or it has a
// name that is only given away, too.
func (prover *prover) losesResult(call *shimast.Node, seen map[*shimast.Symbol]bool) bool {
	place := outerParent(call).parent
	if !prover.analyzer.isReference(call) || place.Kind == shimast.KindExpressionStatement {
		return true
	}

	return place.Kind == shimast.KindVariableDeclaration && place.Name().Kind == shimast.KindIdentifier &&
		isConstantDeclaration(place) && prover.onlyGiven(prover.analyzer.valueSymbol(place.Name()), seen)
}

// storesNoOther reports whether a call stores none of its arguments in another
// one without a message of the ownership rules: those of the standard library
// with more than one argument can.
func (prover *prover) storesNoOther(call *shimast.Node) bool {
	return len(call.Arguments()) == singleArgument || !prover.analyzer.callsStandardLibrary(call)
}

// isLiteralAround reports whether a node is a literal, or a property of one,
// whose parts are values.
func isLiteralAround(node *shimast.Node) bool {
	switch node.Kind {
	case shimast.KindArrayLiteralExpression, shimast.KindObjectLiteralExpression, shimast.KindPropertyAssignment,
		shimast.KindShorthandPropertyAssignment:
		return true
	default:
		return false
	}
}
