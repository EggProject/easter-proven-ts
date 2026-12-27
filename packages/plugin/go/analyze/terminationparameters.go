package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// areTwoLists reports whether no call in the program gives two parameters of a
// function the same list: every one shows it by itself (showsTwoLists). A call of
// another program can give one list twice. The emitted code then stops the loop with
// an error, because it checks the size of what the loop reads (sizeGuards).
func (analyzer *Analyzer) areTwoLists(first, second *shimast.Symbol) bool {
	function := functionOfParameter(first)

	return function != nil && first != second && function == functionOfParameter(second) &&
		!analyzer.isAssignedIn(first, function) && !analyzer.isAssignedIn(second, function) &&
		!mentionsArguments(function) && analyzer.isOnlyCalled(function, func(call *shimast.Node) bool {
		return analyzer.showsTwoLists(argumentFor(call, first), argumentFor(call, second))
	})
}

// areTwoParameters is areTwoLists for the values that two expressions start with.
func (analyzer *Analyzer) areTwoParameters(one, other holderRoot) bool {
	return one.origin == parameterOrigin && other.origin == parameterOrigin && !one.isPath && !other.isPath &&
		analyzer.areTwoLists(one.symbol, other.symbol)
}

// isNeverGiven reports whether no call in the program gives a parameter the list of a
// constant that its module keeps for itself: every call makes another one, or names a
// variable that holds another one. An exported constant stands in every program that
// imports it, so nothing shows this about it. Where the module hands the list out in
// another way, the emitted code stops the loop, as it does for areTwoLists.
func (analyzer *Analyzer) isNeverGiven(constant, parameter *shimast.Symbol) bool {
	function := functionOfParameter(parameter)

	return function != nil && isConstant(constant) && analyzer.holdsNewValue(constant) &&
		analyzer.isKeptByModule(constant.ValueDeclaration()) && !analyzer.isAssignedIn(parameter, function) &&
		!mentionsArguments(function) && analyzer.isOnlyCalled(function, func(call *shimast.Node) bool {
		argument := argumentFor(call, parameter)

		return argument != nil && (analyzer.makesValue(argument) || analyzer.namesAnotherList(argument, constant))
	})
}

// isKeptByModule reports whether a variable stands at the top of a module that does not
// export it under any name.
func (analyzer *Analyzer) isKeptByModule(declaration *shimast.Node) bool {
	return outerFunction(declaration) == nil && !isGlobalName(declaration) &&
		!slices.ContainsFunc(analyzer.exportedValues(sourceFileOf(declaration)), func(value *shimast.Symbol) bool {
			return value.ValueDeclaration() == declaration
		})
}

// namesAnotherList reports whether an expression is a variable whose declaration makes
// its list, and is not the one of a constant.
func (analyzer *Analyzer) namesAnotherList(expression *shimast.Node, constant *shimast.Symbol) bool {
	root := analyzer.rootOf(expression)

	return root.isMade() && root.symbol != constant
}

// areNeverGiven is isNeverGiven for the values that two expressions start with, in
// either order.
func (analyzer *Analyzer) areNeverGiven(one, other holderRoot) bool {
	if other.origin == parameterOrigin {
		one, other = other, one
	}

	return one.origin == parameterOrigin && other.origin == moduleOrigin && !one.isPath && !other.isPath &&
		analyzer.isNeverGiven(other.symbol, one.symbol)
}

// getsOwnLists reports whether every call gives a parameter a list that the call
// makes, or that only one variable of the caller holds.
func (analyzer *Analyzer) getsOwnLists(parameter *shimast.Symbol) bool {
	return functionOfParameter(parameter) != nil && analyzer.everyCall(parameter, func(call *shimast.Node) bool {
		argument := argumentFor(call, parameter)

		return argument != nil && (analyzer.makesValue(argument) || analyzer.namesOnlyHolder(argument))
	})
}

// everyCall reports whether a condition holds for every call of the function of a
// parameter, and whether the parameter keeps the value that the call gives.
func (analyzer *Analyzer) everyCall(parameter *shimast.Symbol, shows func(call *shimast.Node) bool) bool {
	function := functionOfParameter(parameter)

	return !analyzer.isAssignedIn(parameter, function) && !mentionsArguments(function) &&
		analyzer.runsOnlyByName(function, shows)
}

// argumentFor is what a call gives a parameter, or nil when it gives nothing.
func argumentFor(call *shimast.Node, parameter *shimast.Symbol) *shimast.Node {
	declaration := parameter.ValueDeclaration()

	position := slices.Index(argumentParameters(declaration.Parent), declaration)
	if position < settings.FirstArgument || position >= len(call.Arguments()) {
		return nil
	}

	return call.Arguments()[position]
}

// showsTwoLists reports whether two arguments of a call are different lists: the
// call makes one of them, or only one variable holds one, and the other argument
// does not name this variable.
func (analyzer *Analyzer) showsTwoLists(first, second *shimast.Node) bool {
	return first != nil && second != nil &&
		(analyzer.makesValue(first) || analyzer.makesValue(second) ||
			analyzer.namesOnlyHolder(first) && !analyzer.names(second, first) ||
			analyzer.namesOnlyHolder(second) && !analyzer.names(first, second))
}

// names reports whether an expression names the variable of another one.
func (analyzer *Analyzer) names(expression, variable *shimast.Node) bool {
	symbol := analyzer.variableOf(variable)
	isVariable := func(part *shimast.Node) bool { return analyzer.variableOf(part) == symbol }

	return isVariable(expression) || contains(expression, isVariable)
}

// namesOnlyHolder reports whether an argument is a variable that is the only holder of
// the new list of its declaration: every use of it reads the list, calls a method of
// the library on it, returns it, or lends it to a function that does no more. While
// the list is lent, a parameter names it too, so the call has to stand where the
// variable is declared and not in a function that can run meanwhile.
func (analyzer *Analyzer) namesOnlyHolder(argument *shimast.Node) bool {
	symbol := analyzer.variableOf(argument)
	if symbol == nil || outerAssertion(argument) != nil || !analyzer.holdsNewValue(symbol) ||
		isExportedVariable(symbol.ValueDeclaration()) || !analyzer.runsWith(argument, symbol.ValueDeclaration()) {
		return false
	}

	lent := map[*shimast.Node]bool{}

	return !slices.ContainsFunc(analyzer.usesOf(symbol), func(use *shimast.Node) bool {
		return !analyzer.keepsHolder(use, symbol.ValueDeclaration()) && !analyzer.lendsList(use, lent)
	})
}

// lendsList reports whether a use of a list is an argument of a function of the
// program whose parameter gives the list to nothing else, also not to its caller.
func (analyzer *Analyzer) lendsList(use *shimast.Node, lent map[*shimast.Node]bool) bool {
	parameter := analyzer.lentParameter(withOuter(use))
	if parameter == nil {
		return false
	}

	if lent[parameter] {
		return true
	}

	lent[parameter] = true

	return parameter.Symbol() != nil && parameter.Name().Kind == shimast.KindIdentifier &&
		parameter.AsParameterDeclaration().DotDotDotToken == nil &&
		!slices.ContainsFunc(analyzer.usesOf(parameter.Symbol()), func(inner *shimast.Node) bool {
			return withOuter(inner).Parent.Kind == shimast.KindReturnStatement ||
				!analyzer.keepsHolder(inner, parameter) && !analyzer.lendsList(inner, lent)
		})
}

// lentParameter is the parameter that gets an argument of a call, when the call shows
// which one it is, or nil.
func (analyzer *Analyzer) lentParameter(argument *shimast.Node) *shimast.Node {
	call := argument.Parent
	if call.Kind != shimast.KindCallExpression || hidesArguments(call) || outerAssertion(argument) != nil {
		return nil
	}

	function := analyzer.calledFunction(call, skipOuter(call.Expression()))
	position := slices.Index(call.Arguments(), argument)

	if function == nil || position < settings.FirstArgument || !isPlainFunction(function) ||
		mentionsArguments(function) || position >= len(argumentParameters(function)) {
		return nil
	}

	return argumentParameters(function)[position]
}

// hidesArguments reports whether a spread hides which values the parameters of a call
// get.
func hidesArguments(call *shimast.Node) bool {
	return slices.ContainsFunc(call.Arguments(), func(argument *shimast.Node) bool {
		return argument.Kind == shimast.KindSpreadElement
	})
}

// functionOfParameter is the function that gets the value of a variable from its
// caller, or nil. A default value can be the value of another parameter.
func functionOfParameter(symbol *shimast.Symbol) *shimast.Node {
	declaration := symbol.ValueDeclaration()
	if declaration == nil || declaration.Kind != shimast.KindParameter || declaration.Initializer() != nil ||
		declaration.AsParameterDeclaration().DotDotDotToken != nil {
		return nil
	}

	return declaration.Parent
}

// runsOnlyByName reports whether the program calls a function only directly by its
// name, and whether a condition holds for each of these calls. Another way to run
// it, such as call, apply, a callback or an interface with the same member, hides
// the arguments.
func (analyzer *Analyzer) runsOnlyByName(function *shimast.Node, shows func(call *shimast.Node) bool) bool {
	declaration := declarationOfFunction(function)

	return declaration != nil && !isVisibleOutside(declaration) && analyzer.isOnlyCalled(function, shows)
}

// isOnlyCalled is runsOnlyByName for the calls in the program: another program can
// call the function too.
func (analyzer *Analyzer) isOnlyCalled(function *shimast.Node, shows func(call *shimast.Node) bool) bool {
	declaration := declarationOfFunction(function)
	if declaration == nil || declaration.ModifierFlags()&shimast.ModifierFlagsDefault != noFlags {
		return false
	}

	name := declaration.Name()

	return analyzer.everyNode(func(node *shimast.Node) bool {
		return node == name || !isNamed(node, nameText(name)) || isCalledName(node, shows) || keepsName(node) ||
			declaration.Kind == shimast.KindMethodDeclaration && declaresName(node) ||
			declaration.Kind != shimast.KindMethodDeclaration && !analyzer.canStandFor(node, declaration)
	})
}

// keepsName reports whether a name stands in an import or an export that gives the
// function no second name.
func keepsName(name *shimast.Node) bool {
	switch specifier := name.Parent; specifier.Kind {
	case shimast.KindImportSpecifier, shimast.KindExportSpecifier:
		return specifier.PropertyName() == nil
	default:
		return false
	}
}

// isVisibleOutside reports whether another program can call a function by its name:
// it is exported, it is a method without a private name, or its file is no module, so
// that its name is known everywhere. TypeScript lets another program call a method
// with the modifier private as list["add"](1). A name in an export specifier or in
// export = is a mention that is no call.
func isVisibleOutside(declaration *shimast.Node) bool {
	switch declaration.Kind {
	case shimast.KindMethodDeclaration:
		return declaration.Name().Kind != shimast.KindPrivateIdentifier
	case shimast.KindVariableDeclaration:
		return isExportedVariable(declaration) || isGlobalName(declaration)
	default:
		return declaration.ModifierFlags()&shimast.ModifierFlagsExport != noFlags || isGlobalName(declaration)
	}
}

// isGlobalName reports whether a declaration stands at the top of a file that is no
// module.
func isGlobalName(declaration *shimast.Node) bool {
	return outerFunction(declaration) == nil && sourceFileOf(declaration).ExternalModuleIndicator == nil
}

// declaresName reports whether a name is that of another declaration, which takes
// no value from the method of the same name. An interface or a class can stand for
// the class of the method, so the calls of every method with this name count.
func declaresName(name *shimast.Node) bool {
	switch parent := name.Parent; parent.Kind {
	case shimast.KindMethodDeclaration, shimast.KindMethodSignature, shimast.KindPropertyDeclaration,
		shimast.KindPropertySignature, shimast.KindFunctionDeclaration, shimast.KindVariableDeclaration,
		shimast.KindParameter, shimast.KindGetAccessor, shimast.KindSetAccessor:
		return parent.Name() == name
	default:
		return false
	}
}

// canStandFor reports whether a name stands for a declaration, or for something that is
// not known.
func (analyzer *Analyzer) canStandFor(name, declaration *shimast.Node) bool {
	symbol := analyzer.namedSymbol(name)
	if symbol == nil {
		return true
	}

	found := analyzer.checker.SkipAlias(symbol).ValueDeclaration()

	return found == nil || found == declaration
}

// namedSymbol is what a name stands for as a value, or nil: in { list } it is the
// variable and not the field.
func (analyzer *Analyzer) namedSymbol(name *shimast.Node) *shimast.Symbol {
	if name.Parent.Kind == shimast.KindShorthandPropertyAssignment {
		return analyzer.checker.GetShorthandAssignmentValueSymbol(name.Parent)
	}

	return analyzer.checker.GetSymbolAtLocation(name)
}

// everyNode reports whether a condition holds for every node of the program that is
// no declaration, also of a file that the configuration excludes.
func (analyzer *Analyzer) everyNode(accepts func(node *shimast.Node) bool) bool {
	accepted := true

	var visit func(node *shimast.Node) bool

	visit = func(node *shimast.Node) bool {
		if accepted = accepts(node); accepted {
			node.ForEachChild(visit)
		}

		return !accepted
	}

	for _, file := range analyzer.program.SourceFiles() {
		if accepted && !file.IsDeclarationFile {
			file.AsNode().ForEachChild(visit)
		}
	}

	return accepted
}

// ownMethod is the method that a call such as this.#add(value) runs, or nil. Only the
// code of the class can name a hidden member, and no code of the program writes this
// one.
func (analyzer *Analyzer) ownMethod(callee *shimast.Node) *shimast.Node {
	if callee.Kind != shimast.KindPropertyAccessExpression ||
		skipOuter(callee.Expression()).Kind != shimast.KindThisKeyword {
		return nil
	}

	symbol := analyzer.checker.GetSymbolAtLocation(callee.Name())
	if symbol == nil || symbol.ValueDeclaration() == nil {
		return nil
	}

	declaration := symbol.ValueDeclaration()
	name := nameText(callee.Name())

	if declaration.Kind != shimast.KindMethodDeclaration || !analyzer.isHiddenMember(declaration) ||
		!analyzer.everyNode(func(node *shimast.Node) bool {
			return !isNamed(node, name) || !givesMember(node) || !analyzer.canStandFor(node, declaration)
		}) {
		return nil
	}

	return declaration
}

// isPrivateMember reports whether only the class of a member can name it.
func isPrivateMember(member *shimast.Node) bool {
	return member.ModifierFlags()&shimast.ModifierFlagsPrivate != noFlags ||
		member.Name().Kind == shimast.KindPrivateIdentifier
}

// givesMember reports whether a name can be that of a member that gets another
// value: it stands behind a point or in brackets where a value is written.
func givesMember(name *shimast.Node) bool {
	access := name.Parent

	switch access.Kind {
	case shimast.KindPropertyAccessExpression, shimast.KindElementAccessExpression:
		return access.Expression() != name && isWriteTarget(access)
	default:
		return name.Kind == shimast.KindStringLiteral || name.Kind == shimast.KindNoSubstitutionTemplateLiteral
	}
}

// declarationOfFunction is what gives a function its name: a function declaration,
// a method of a class, or the constant that holds a function expression.
func declarationOfFunction(function *shimast.Node) *shimast.Node {
	switch function.Kind {
	case shimast.KindFunctionDeclaration:
		if function.Name() != nil {
			return function
		}
	case shimast.KindMethodDeclaration:
		if isClass(function.Parent) && function.Name().Kind != shimast.KindComputedPropertyName {
			return function
		}
	case shimast.KindArrowFunction, shimast.KindFunctionExpression:
		return constantOfFunction(function)
	default:
	}

	return nil
}

// constantOfFunction is the constant that holds a function expression, or nil.
func constantOfFunction(function *shimast.Node) *shimast.Node {
	parent := withOuter(function).Parent
	if parent.Kind == shimast.KindVariableDeclaration && isConstantDeclaration(parent) &&
		parent.Name().Kind == shimast.KindIdentifier {
		return parent
	}

	return nil
}

// isNamed reports whether a node is a name, or a text that can be one.
func isNamed(node *shimast.Node, name string) bool {
	switch node.Kind {
	case shimast.KindIdentifier, shimast.KindPrivateIdentifier, shimast.KindStringLiteral,
		shimast.KindNoSubstitutionTemplateLiteral:
		return nameText(node) == name
	default:
		return false
	}
}

// isCalledName reports whether a name is that of the function that a call runs whose
// arguments are visible and pass a condition.
func isCalledName(name *shimast.Node, shows func(call *shimast.Node) bool) bool {
	if parent := name.Parent; parent.Kind == shimast.KindPropertyAccessExpression && parent.Name() == name {
		name = parent
	}

	callee := withOuter(name)
	call := callee.Parent

	return call.Kind == shimast.KindCallExpression && call.Expression() == callee && !hidesArguments(call) &&
		shows(call)
}

// ownListField is the field that an expression such as this.items reads, when the
// list of the field is made with the object and nothing else ever holds it, or nil.
func (analyzer *Analyzer) ownListField(expression *shimast.Node) *shimast.Symbol {
	expression = skipOuter(expression)
	if expression.Kind != shimast.KindPropertyAccessExpression ||
		skipOuter(expression.Expression()).Kind != shimast.KindThisKeyword {
		return nil
	}

	symbol := analyzer.checker.GetSymbolAtLocation(expression.Name())
	if symbol == nil || symbol.ValueDeclaration() == nil {
		return nil
	}

	declaration := symbol.ValueDeclaration()
	if declaration.Kind != shimast.KindPropertyDeclaration || !isPrivateMember(declaration) ||
		declaration.Initializer() == nil || !analyzer.makesValue(declaration.Initializer()) ||
		!analyzer.keepsField(declaration) {
		return nil
	}

	return symbol
}

// keepsField reports whether every use of the name of a private field reads this
// field of this, or calls a method of the library on it that does not give the list
// away. A use under the same name that is something else counts as one that does.
func (analyzer *Analyzer) keepsField(declaration *shimast.Node) bool {
	name := declaration.Name()

	return analyzer.everyNode(func(node *shimast.Node) bool {
		return node == name || !isNamed(node, nameText(name)) || analyzer.keepsListOf(node, declaration)
	})
}

// keepsListOf reports whether a name is that of something else than the field, or a
// use of the field that gives its list to nothing else.
func (analyzer *Analyzer) keepsListOf(name, declaration *shimast.Node) bool {
	symbol := analyzer.checker.GetSymbolAtLocation(name)
	if symbol == nil || symbol.ValueDeclaration() == nil {
		return false
	}

	access := name.Parent
	isAccess := access.Kind == shimast.KindPropertyAccessExpression && access.Name() == name

	if symbol.ValueDeclaration() != declaration {
		return isAccess || !readsByPattern(name)
	}

	return isAccess && analyzer.keepsList(withOuter(access))
}

// readsByPattern reports whether a name stands in a pattern, which reads the field
// under a name of its own.
func readsByPattern(name *shimast.Node) bool {
	part := name.Parent

	return part.Kind == shimast.KindBindingElement || part.Parent != nil &&
		part.Parent.Kind == shimast.KindObjectLiteralExpression && isAssignmentTarget(part.Parent)
}

// keepsList reports whether what stands around an expression reads the list that it
// gives, or calls a method of the library on it that does not give the list away.
func (analyzer *Analyzer) keepsList(use *shimast.Node) bool {
	switch parent := use.Parent; parent.Kind {
	case shimast.KindSpreadElement:
		return true
	case shimast.KindForOfStatement:
		return parent.Expression() == use
	case shimast.KindElementAccessExpression:
		return parent.Expression() == use && callOf(parent) == nil
	case shimast.KindPropertyAccessExpression:
		return analyzer.keepsReceiver(parent)
	default:
		return false
	}
}

// keepsReceiver reports whether an access of a member, with the call of it, gives the
// list in front of the member to nothing else.
func (analyzer *Analyzer) keepsReceiver(access *shimast.Node) bool {
	call := callOf(access)

	return call == nil || call.Kind == shimast.KindCallExpression && analyzer.callsStandardLibrary(call) &&
		!analyzer.givesReceiver(call, access.Name().Text())
}
