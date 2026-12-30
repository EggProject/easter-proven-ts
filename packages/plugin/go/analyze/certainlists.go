package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// originSearch looks for where the value of an expression comes from.
type originSearch struct {
	analyzer *Analyzer
	// fields are the fields that are looked at: one that gets a value made from its own one
	// is as certain as its other values.
	fields map[*shimast.Symbol]bool
	// parameters are the parameters and variables that are looked at, in the same way.
	parameters map[*shimast.Symbol]bool
}

// isCertainList reports whether an expression gives a list or a text of the language, and not
// only a value with the type of one: a class of the program can have that type and a length of
// its own. The library or a literal makes it, or the function checks it at its entry.
func (analyzer *Analyzer) isCertainList(expression *shimast.Node) bool {
	search := &originSearch{
		analyzer: analyzer, fields: map[*shimast.Symbol]bool{}, parameters: map[*shimast.Symbol]bool{},
	}

	return analyzer.readsAsList(expression) && (search.isCertain(expression) || analyzer.guardsList(expression))
}

// guardsList makes the emitted code check that the value whose length is read is a list or a text,
// and reports whether it can: the program itself puts nothing else there, so only an object of
// another program can be something else. The check at the entry of a function sees a place once, and
// does not see the parts of a type that an argument or a mapping makes: Node<number>, Readonly<Tree>.
// Without a value, reading the length throws, and nothing behind it runs, except in an optional chain.
func (analyzer *Analyzer) guardsList(expression *shimast.Node) bool {
	if expression.Parent.Flags&shimast.NodeFlagsOptionalChain != noFlags || outerAssertion(expression) != nil {
		return false
	}

	if analyzer.isCheckedView(expression) {
		analyzer.guardType(expression, isView)

		return true
	}

	if !analyzer.holdsOnlyLists(expression) && !analyzer.isHeldList(expression) {
		return false
	}

	analyzer.guardType(expression, isList)

	return true
}

// holdsOnlyLists reports whether every object of the program that can stand in a parameter or in a
// member is known, and each of them is a list.
func (analyzer *Analyzer) holdsOnlyLists(list *shimast.Node) bool {
	if !analyzer.isStatedOutside(list) {
		return false
	}

	search := &originSearch{analyzer: analyzer, fields: nil, parameters: nil}
	objects := analyzer.objectsOf(list)

	return len(objects) > settings.EmptyLength && !slices.ContainsFunc(objects, search.isOtherObject)
}

// isHeldList reports whether an expression comes from a place whose type is checked: a field, an
// element or a result. A program that makes a list with a length of its own, by a class, a Proxy or
// an assertion, is told so when it is built.
func (analyzer *Analyzer) isHeldList(expression *shimast.Node) bool {
	return analyzer.trustOf(expression).checked && analyzer.fixedKind(expression) == noGuard &&
		!analyzer.declaresMember(lengthProperty) && analyzer.replacedOperationOf(expression, lengthProperty) == "" &&
		analyzer.isReadFromPlace(expression)
}

// isReadFromPlace reports whether an expression, or the one that gives a constant its value, reads a
// field, an element or a value of a Map, or is a list written in the code. A call can give a list
// that the program shows to be none, and so can an assertion.
func (analyzer *Analyzer) isReadFromPlace(expression *shimast.Node) bool {
	if outerAssertion(expression) != nil {
		return false
	}

	expression = skipOuter(expression)

	if sides := choicesOf(expression); sides != nil {
		return all(sides, analyzer.isReadFromPlace)
	}

	switch expression.Kind {
	case shimast.KindIdentifier:
		symbol := analyzer.variableOf(expression)

		return symbol != nil && isNamedConstant(symbol.ValueDeclaration()) &&
			analyzer.isReadFromPlace(symbol.ValueDeclaration().Initializer())
	case shimast.KindCallExpression:
		return analyzer.receiverOf(expression, getMethod) != nil
	default:
		return isMemberRead(expression) || isWrittenList(expression.Kind)
	}
}

func (search *originSearch) isCertain(expression *shimast.Node) bool {
	if outerAssertion(expression) != nil {
		return false
	}

	expression = skipOuter(expression)

	return isWrittenList(expression.Kind) || search.isCertainRead(expression)
}

// isStatedOutside reports whether a list stands in a parameter that keeps its value, or in a
// member. What a field of this holds is judged by its writes (isCertainField).
func (analyzer *Analyzer) isStatedOutside(list *shimast.Node) bool {
	list = skipOuter(list)
	if isMemberAccess(list) {
		return skipOuter(list.Expression()).Kind != shimast.KindThisKeyword
	}

	symbol := analyzer.namedVariable(list)

	return symbol != nil && symbol.ValueDeclaration() != nil &&
		symbol.ValueDeclaration().Kind == shimast.KindParameter && !analyzer.isGivenAgain(symbol)
}

// makesCertainList reports whether new makes a list of the library, or one of a class of the
// project.
func (analyzer *Analyzer) makesCertainList(made *shimast.Node) bool {
	return analyzer.isPlainList(made) || analyzer.makesOwnList(made)
}

// makesOwnList reports whether an expression makes an object of a class of the project that
// extends Array.
func (analyzer *Analyzer) makesOwnList(made *shimast.Node) bool {
	callee := skipOuter(made.Expression())

	return analyzer.namesClass(callee) &&
		analyzer.isListClass(analyzer.withoutAlias(analyzer.checker.GetSymbolAtLocation(callee)).ValueDeclaration())
}

// readsAsList reports whether the type of an expression is a list or a text, or a class that
// extends Array.
func (analyzer *Analyzer) readsAsList(expression *shimast.Node) bool {
	return analyzer.hasLengthOfList(expression) || analyzer.hasListClass(expression)
}

// hasListClass reports whether the type of an expression is a class of the project that extends
// Array.
func (analyzer *Analyzer) hasListClass(expression *shimast.Node) bool {
	current := analyzer.checker.GetTypeAtLocation(expression)

	return current != nil && current.Symbol() != nil && current.Symbol().ValueDeclaration() != nil &&
		isClass(current.Symbol().ValueDeclaration()) && analyzer.isListClass(current.Symbol().ValueDeclaration())
}

// isListClass reports whether a class of the project extends Array: its objects are lists of the
// language, whose length no class can declare again
// (https://tc39.es/ecma262/multipage/ordinary-and-exotic-objects-behaviours.html#sec-arraycreate).
func (analyzer *Analyzer) isListClass(class *shimast.Node) bool {
	for seen := map[*shimast.Node]bool{}; !seen[class] && analyzer.makesPlainly(class); {
		seen[class] = true

		base := baseClause(class)
		if base.Kind == shimast.KindExpressionWithTypeArguments {
			base = base.Expression()
		}

		base = skipOuter(base)
		if !analyzer.namesClass(base) {
			return base.Kind == shimast.KindIdentifier && base.Text() == arrayTypeName && analyzer.isGlobalLibrary(base)
		}

		class = analyzer.withoutAlias(analyzer.checker.GetSymbolAtLocation(base)).ValueDeclaration()
	}

	return false
}

// makesPlainly reports whether a class of the project gives the object that its base has made.
func (analyzer *Analyzer) makesPlainly(class *shimast.Node) bool {
	return baseClause(class) != nil && !constructorReturns(class) && !hasDecorator(class) &&
		analyzer.isProjectFile(sourceFileOf(class))
}

// isWrittenList reports whether an expression of a kind writes a list or a text in the code.
func isWrittenList(kind shimast.Kind) bool {
	return kind == shimast.KindArrayLiteralExpression || kind == shimast.KindTemplateExpression ||
		kind == shimast.KindStringLiteral || kind == shimast.KindNoSubstitutionTemplateLiteral
}

// isCertainRead is isCertain for an expression that is no list written in the code.
func (search *originSearch) isCertainRead(expression *shimast.Node) bool {
	switch expression.Kind {
	case shimast.KindNewExpression:
		return search.analyzer.makesCertainList(expression)
	case shimast.KindCallExpression:
		return search.isCertainCall(expression) || search.analyzer.readsGroup(expression)
	case shimast.KindConditionalExpression, shimast.KindBinaryExpression:
		choices := choicesOf(expression)

		return len(choices) > settings.EmptyLength && all(choices, search.isCertain)
	case shimast.KindPropertyAccessExpression:
		return search.isCertainField(expression) || search.analyzer.readsNewValue(expression)
	case shimast.KindIdentifier:
		return search.isCertainName(expression)
	default:
		return false
	}
}

// isCertainCall is isCertain for a call: a method such as map gives a list of the class of its
// own list.
func (search *originSearch) isCertainCall(call *shimast.Node) bool {
	if search.analyzer.givesMatch(call) {
		return true
	}

	if !search.analyzer.makesList(call) {
		return false
	}

	receiver := skipOuter(call.Expression()).Expression()
	given := search.analyzer.checker.GetTypeAtLocation(receiver)

	return !search.analyzer.isArrayLike(given) || search.isCertain(receiver)
}

// givesMatch reports whether a call is text.match(pattern) with a pattern that runs only the code
// of the library, so that it gives a list of its own or null. No code writes under the key
// Symbol.match, which could give a pattern another function
// (https://tc39.es/ecma262/multipage/text-processing.html#sec-regexp.prototype-%symbol.match%).
func (analyzer *Analyzer) givesMatch(call *shimast.Node) bool {
	receiver := analyzer.receiverOf(call, matchMethod)

	return receiver != nil && analyzer.isPrimitive(receiver) && analyzer.matchesPlainly(call) &&
		!slices.ContainsFunc(analyzer.writtenNames(matchMethod), func(name *shimast.Node) bool {
			return !analyzer.onlyReadsMatch(name)
		})
}

// onlyReadsMatch reports whether the name match stands behind a text, or in a read of a member
// under the key Symbol.match.
func (analyzer *Analyzer) onlyReadsMatch(name *shimast.Node) bool {
	access := name.Parent
	if !isMemberAccess(access) || accessedName(access) != name {
		return false
	}

	read := access.Parent

	return analyzer.isPrimitive(access.Expression()) || read.Kind == shimast.KindElementAccessExpression &&
		read.AsElementAccessExpression().ArgumentExpression == access && !isWriteTarget(read)
}

func (search *originSearch) isCertainName(name *shimast.Node) bool {
	symbol := search.analyzer.namedVariable(name)
	if symbol == nil || symbol.ValueDeclaration() == nil {
		return false
	}

	declaration := symbol.ValueDeclaration()
	if search.analyzer.isGivenAgain(symbol) {
		return search.isAlwaysCertain(symbol)
	}

	if declaration.Kind == shimast.KindParameter {
		return search.analyzer.checksList(declaration) && runsBehindEntry(name, declaration) ||
			search.isCertainParameter(symbol)
	}

	// The value stands in front of the name, so the search goes only back.
	return isNamedConstant(declaration) && sourceFileOf(declaration) == sourceFileOf(name) &&
		declaration.End() <= name.Pos() && search.isCertain(declaration.Initializer())
}

// isAlwaysCertain reports whether each value that a variable of a function gets is a certain list:
// that of its declaration, and that of every assignment.
func (search *originSearch) isAlwaysCertain(variable *shimast.Symbol) bool {
	declaration := variable.ValueDeclaration()
	if len(variable.Declarations()) != singleDeclaration || declaration.Kind != shimast.KindVariableDeclaration ||
		outerFunction(declaration) == nil || declaration.Initializer() == nil {
		return false
	}

	if search.parameters[variable] {
		return true
	}

	search.parameters[variable] = true

	return search.isCertain(declaration.Initializer()) &&
		search.analyzer.everyUse(variable, func(mention *shimast.Node) bool {
			if !isWriteTarget(mention) || mention.Parent == declaration {
				return true
			}

			assignment := withOuter(mention).Parent

			return isPlainAssignment(assignment) && search.isCertain(assignment.AsBinaryExpression().Right)
		})
}

// isCertainParameter reports whether every call of a function gives a parameter a certain list,
// and no other program can call it.
func (search *originSearch) isCertainParameter(parameter *shimast.Symbol) bool {
	if functionOfParameter(parameter) == nil {
		return false
	}

	if search.parameters[parameter] {
		return true
	}

	search.parameters[parameter] = true

	return search.analyzer.everyCall(parameter, func(call *shimast.Node) bool {
		argument := argumentFor(call, parameter)

		return argument != nil && !hidesArguments(call) && search.isCertain(argument)
	})
}

// readsGroup reports whether a call reads a list of a Map that Map.groupBy made, and that
// nothing but such calls uses: the library makes each list in it
// (https://tc39.es/ecma262/multipage/keyed-collections.html#sec-map.groupby).
func (analyzer *Analyzer) readsGroup(call *shimast.Node) bool {
	receiver := analyzer.receiverOf(call, getMethod)
	if receiver == nil {
		return false
	}

	groups := analyzer.namedVariable(receiver)
	if groups == nil || !isConstant(groups) || analyzer.replacedOperationOf(receiver, getMethod) != "" {
		return false
	}

	return analyzer.makesGroups(groups.ValueDeclaration().Initializer()) &&
		analyzer.everyUse(groups, func(mention *shimast.Node) bool {
			return mention.Parent == groups.ValueDeclaration() || analyzer.onlyReadsMap(mention)
		})
}

// makesGroups reports whether an expression is a call of Map.groupBy.
func (analyzer *Analyzer) makesGroups(made *shimast.Node) bool {
	if made == nil || outerAssertion(made) != nil {
		return false
	}

	source := analyzer.receiverOf(skipOuter(made), groupByMethod)

	return source != nil && accessedNameIsOf(source, mapTypeName) && analyzer.isGlobalLibrary(source)
}

// receiverOf is the object of a call of a method of the library with a name, or nil.
func (analyzer *Analyzer) receiverOf(call *shimast.Node, method string) *shimast.Node {
	if call.Kind != shimast.KindCallExpression {
		return nil
	}

	callee := skipOuter(call.Expression())
	if callee.Kind != shimast.KindPropertyAccessExpression || callee.Name().Text() != method ||
		!analyzer.callsStandardLibrary(call) {
		return nil
	}

	return skipOuter(callee.Expression())
}

// onlyReadsMap reports whether a mention of a Map calls a method that puts nothing into it and
// hands it to nobody, or reads its size.
func (*Analyzer) onlyReadsMap(mention *shimast.Node) bool {
	access := mention.Parent

	return access.Kind == shimast.KindPropertyAccessExpression && access.Expression() == mention &&
		!isWriteTarget(access) && slices.Contains([]string{
		getMethod, hasMethod, keysMethod, valuesMethod, entriesMethod, sizeName,
	}, access.Name().Text())
}

// readsNewValue reports whether an expression reads a member of a value that it makes itself:
// the list errors of a new AggregateError, or a text of what a function of a package gives. No
// other code had the value in between, and no object of the program has the type of a text.
func (analyzer *Analyzer) readsNewValue(access *shimast.Node) bool {
	symbol := analyzer.checker.GetSymbolAtLocation(access.Name())
	made := skipOuter(access.Expression())

	switch {
	case symbol == nil || outerAssertion(access.Expression()) != nil:
		return false
	case made.Kind == shimast.KindNewExpression:
		return isPlatformSymbol(symbol) && analyzer.isGlobalLibrary(skipOuter(made.Expression()))
	case made.Kind == shimast.KindCallExpression:
		return isDeclaredOutside(symbol) && !isPlatformSymbol(symbol) &&
			analyzer.isPrimitive(access) && analyzer.runsOutside(made)
	default:
		return false
	}
}

// runsOutside reports whether a call runs a function that no file of the project declares.
func (analyzer *Analyzer) runsOutside(call *shimast.Node) bool {
	declaration := analyzer.declarationOfCall(call)

	return declaration != nil && !analyzer.isProjectFile(sourceFileOf(declaration))
}

// isGivenAgain reports whether something can give a variable another value after its declaration.
// It asks the index of the names, so many lengths in one file cost one walk through the project.
func (analyzer *Analyzer) isGivenAgain(symbol *shimast.Symbol) bool {
	places, isKnown := analyzer.placesNaming(symbol)

	return !isKnown || len(symbol.Declarations()) != singleDeclaration ||
		slices.ContainsFunc(places, func(place *shimast.Node) bool {
			return place.Parent != symbol.ValueDeclaration() && isWriteTarget(place)
		})
}

// isCertainField is isCertain for this.name, with a field that only the program writes: every
// value that it gets is certain, and no class that extends this one gives it another one.
func (search *originSearch) isCertainField(access *shimast.Node) bool {
	symbol := search.analyzer.checker.GetSymbolAtLocation(access.Name())
	if access.Expression().Kind != shimast.KindThisKeyword || symbol == nil ||
		!search.analyzer.isWrittenInside(symbol.ValueDeclaration()) {
		return false
	}

	if search.fields[symbol] {
		return true
	}

	search.fields[symbol] = true

	return search.analyzer.everyUse(symbol, search.givesCertain) &&
		!slices.ContainsFunc(search.analyzer.objectsOf(access), search.isOtherObject)
}

// isWrittenInside reports whether a field is one of a class that no code outside of the
// program can write or declare again.
func (analyzer *Analyzer) isWrittenInside(field *shimast.Node) bool {
	if field == nil || field.Kind != shimast.KindPropertyDeclaration || !analyzer.isProjectFile(sourceFileOf(field)) ||
		!isInstanceField(field) {
		return false
	}

	return field.Name().Kind == shimast.KindPrivateIdentifier ||
		field.ModifierFlags()&shimast.ModifierFlagsPrivate != noFlags ||
		isClass(field.Parent) && analyzer.onlyNameOfClass(field.Parent)
}

// onlyNameOfClass reports whether no code outside of the program can name a class.
func (analyzer *Analyzer) onlyNameOfClass(class *shimast.Node) bool {
	return class.Kind == shimast.KindClassDeclaration && class.Name() != nil && !analyzer.isVisibleOutside(class)
}

// givesCertain reports whether a mention of a field reads it, or gives it a certain list.
func (search *originSearch) givesCertain(mention *shimast.Node) bool {
	if declaration := mention.Parent; declaration.Kind == shimast.KindPropertyDeclaration {
		return declaration.Initializer() == nil || search.isCertain(declaration.Initializer())
	}

	target := mention.Parent
	if !isMemberAccess(target) || !isWriteTarget(target) {
		return isMemberAccess(target)
	}

	assignment := withOuter(target).Parent

	return isPlainAssignment(assignment) && search.isCertain(assignment.AsBinaryExpression().Right)
}

// isOtherObject reports whether an object of the program is no list.
func (search *originSearch) isOtherObject(held *entity) bool {
	if held.isGiven() || held.node == nil {
		return !held.isGiven()
	}

	if held.node.Kind == shimast.KindNewExpression && search.analyzer.makesOwnList(held.node) {
		return false
	}

	return held.node.Kind != shimast.KindArrayLiteralExpression &&
		(held.node.Kind != shimast.KindCallExpression || !search.analyzer.callsStandardLibrary(held.node))
}

// checksList reports whether the check at the entry of a function makes sure that a parameter
// is what its type says, as far as a list and a text are concerned: a test such as
// Array.isArray(value) then leaves nothing else that has the type of a list.
func (analyzer *Analyzer) checksList(declaration *shimast.Node) bool {
	parameter := declaration.AsParameterDeclaration()
	if parameter.DotDotDotToken != nil {
		return declaration.Name().Kind == shimast.KindIdentifier
	}

	return parameter.Type != nil && declaration.Name().Kind == shimast.KindIdentifier &&
		holdsNoOtherObject(analyzer.shapeOf(parameter.Type))
}

// holdsNoOtherObject reports whether the check of a type lets no object pass that is no list.
func holdsNoOtherObject(checked *shape) bool {
	switch checked.kind {
	case shapeArray, shapeTuple, shapeLiteral, shapeTypeof:
		return true
	case shapeScalar:
		return checked.contract.DefinitionError == nil
	case shapeUnion:
		return len(checked.members) > settings.EmptyLength && all(checked.members, holdsNoOtherObject)
	default:
		return false
	}
}
