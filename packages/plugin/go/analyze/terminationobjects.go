package analyze

import (
	shimast "github.com/microsoft/typescript-go/shim/ast"
)

// areListsOfTwoObjects reports whether two expressions such as this.#items and other.#items read
// the lists of two objects of one class. Each object makes the list of such a field itself, and the
// field keeps it (listMadeWith), so two objects have two lists. They are two when no call
// in the program gives the function one object twice. A call of another program can do that; the
// emitted code then stops the loop, because it checks the size of what the loop reads (sizeGuards).
func (analyzer *Analyzer) areListsOfTwoObjects(one, other *shimast.Node) bool {
	first, second := analyzer.listMadeWith(one), analyzer.listMadeWith(other)
	if first == nil || second == nil {
		return false
	}

	function := outerFunction(one)

	return first == second && function != nil && function == outerFunction(other) &&
		analyzer.areTwoObjects(function, objectRead(one), objectRead(other))
}

// listMadeWith is the field that an expression such as other.items reads, when each object makes a new list
// for it and the program never writes the field, or nil. Other code can hold the list then.
func (analyzer *Analyzer) listMadeWith(expression *shimast.Node) *shimast.Symbol {
	expression = skipOuter(expression)
	if expression.Kind != shimast.KindPropertyAccessExpression {
		return nil
	}

	symbol := analyzer.checker.GetSymbolAtLocation(expression.Name())
	if symbol == nil || symbol.ValueDeclaration() == nil {
		return nil
	}

	declaration := symbol.ValueDeclaration()
	if declaration.Kind != shimast.KindPropertyDeclaration || declaration.Initializer() == nil ||
		declaration.ModifierFlags()&shimast.ModifierFlagsStatic != noFlags ||
		!analyzer.everyNaming(declaration.Name(), analyzer.onlyReadsField) {
		return nil
	}

	return symbol
}

// onlyReadsField reports whether a place with the name of a field declares or reads it, or names a variable. A
// name in a literal can be for Object.assign, and a second class can declare the field again with a list that
// others have.
func (analyzer *Analyzer) onlyReadsField(name *shimast.Node) bool {
	parent := name.Parent
	if parent.Kind == shimast.KindPropertyAccessExpression && parent.Name() == name {
		return !isWriteTarget(parent) && withOuter(parent).Parent.Kind != shimast.KindDeleteExpression
	}

	switch parent.Kind {
	case shimast.KindPropertyDeclaration:
		return parent.Initializer() != nil && analyzer.makesValue(parent.Initializer())
	case shimast.KindPropertySignature:
		return true
	case shimast.KindShorthandPropertyAssignment:
		return false
	case shimast.KindParameter:
		return parent.ModifierFlags() == noFlags
	default:
		return analyzer.isNameOfVariable(name)
	}
}

func (analyzer *Analyzer) isNameOfVariable(name *shimast.Node) bool {
	variable := analyzer.variableOf(name)

	return variable != nil && variable.Flags()&shimast.SymbolFlagsVariable != noFlags
}

// objectRead is the object whose member an expression reads.
func objectRead(access *shimast.Node) *shimast.Node { return skipOuter(skipOuter(access).Expression()) }

// areTwoObjects reports whether every call of a function shows that two of its values, which are this or
// parameters, are different objects. The same value twice is one object, also in a function that no
// call in the program runs.
func (analyzer *Analyzer) areTwoObjects(function, one, other *shimast.Node) bool {
	if one.Kind == other.Kind && analyzer.variableOf(one) == analyzer.variableOf(other) {
		return false
	}

	first, second := analyzer.givenBy(function, one), analyzer.givenBy(function, other)

	return first != nil && second != nil && !mentionsArguments(function) &&
		analyzer.isOnlyCalled(function, func(call *shimast.Node) bool {
			made, otherMade := analyzer.newBehind(first(call)), analyzer.newBehind(second(call))

			return made != nil && otherMade != nil && made != otherMade
		})
}

// givenBy is what a call of a function gives for one of its values: the object in front of the method
// for this, or an argument for a parameter that nothing assigns. It is nil for every other
// expression.
func (analyzer *Analyzer) givenBy(function, value *shimast.Node) func(call *shimast.Node) *shimast.Node {
	if value.Kind == shimast.KindThisKeyword {
		if function.Kind != shimast.KindMethodDeclaration ||
			function.ModifierFlags()&shimast.ModifierFlagsStatic != noFlags {
			return nil
		}

		return receiverOf
	}

	parameter := analyzer.variableOf(value)
	if parameter == nil || functionOfParameter(parameter) != function || analyzer.isAssignedIn(parameter, function) {
		return nil
	}

	return func(call *shimast.Node) *shimast.Node { return argumentGiven(call, parameter) }
}

// receiverOf is the object in front of the method that a call names, or nil.
func receiverOf(call *shimast.Node) *shimast.Node {
	callee := skipOuter(call.Expression())
	if callee.Kind != shimast.KindPropertyAccessExpression {
		return nil
	}

	return callee.Expression()
}

// newBehind is the new expression whose object a value is: the value itself, or the one of the
// constant that it names. Two of them make two objects. A function that runs meanwhile could name the
// constant of an earlier call, so the value has to stand where the constant is declared.
func (analyzer *Analyzer) newBehind(value *shimast.Node) *shimast.Node {
	if value == nil {
		return nil
	}

	made := skipOuter(value)

	if symbol := analyzer.variableOf(made); symbol != nil {
		if !isConstant(symbol) || symbol.ValueDeclaration().Initializer() == nil ||
			!analyzer.runsWith(value, symbol.ValueDeclaration()) {
			return nil
		}

		made = skipOuter(symbol.ValueDeclaration().Initializer())
	}

	if made.Kind != shimast.KindNewExpression || !analyzer.makesOwnObject(made) {
		return nil
	}

	return made
}
