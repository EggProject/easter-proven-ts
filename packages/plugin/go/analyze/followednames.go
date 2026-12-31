package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"
)

// followedName is a name whose value the prover does not know, and whose declared
// type other code relies on: a parameter that may be missing, item?: Item, a name in
// the pattern of a parameter, { item }: Properties, a variable of the function
// around this one, or a field of this. Only what a write through a weaker type does
// to it is followed.
type followedName struct {
	symbol *shimast.Symbol
	// field is the declaration of a field of this, which has no symbol here.
	field *shimast.Node
	value value
	// isReceiver marks this itself: its fields without an object, such as numbers.
	isReceiver bool
}

// followParameter follows the names of a parameter whose values are not known.
func (prover *prover) followParameter(parameter *shimast.Node) {
	if parameter.Type() == nil {
		return
	}

	for _, name := range boundNames(parameter.Name()) {
		symbol := prover.symbolOf(name)

		current := prover.state.at(symbol)
		if symbol == nil || current.isKnown() {
			continue
		}

		prover.follow(
			&followedName{symbol: symbol, field: nil, value: current, isReceiver: false},
			prover.analyzer.followedType(symbol), "parameter "+name.Text())
	}
}

// followCaptured follows a variable of the function around this one, which goes on
// with the variable after this one returns.
func (prover *prover) followCaptured(symbol *shimast.Symbol) {
	if symbol == nil || symbol.ValueDeclaration() == nil || functionAround(symbol.ValueDeclaration()) == nil ||
		within(symbol.ValueDeclaration(), prover.scope) {
		return
	}

	prover.follow(
		&followedName{symbol: symbol, field: nil, value: unknownValue(), isReceiver: false},
		prover.analyzer.followedType(symbol), "variable "+symbol.Name())
}

// followedType is the type that other code relies on for a name, or nil.
func (analyzer *Analyzer) followedType(symbol *shimast.Symbol) *shape {
	if declared := analyzer.bindingType(symbol); declared != nil {
		return declared
	}

	return analyzer.madeVariable(symbol)
}

// follow follows a name whose declared type is known, when it can hold an object.
func (prover *prover) follow(name *followedName, declared *shape, text string) {
	if declared == nil {
		return
	}

	inner, _ := optionalInner(declared)
	if holdsNoObject(inner) || !prover.analyzer.hasConditions(inner) || slices.ContainsFunc(
		prover.followed, func(known *followedName) bool {
			return known.symbol == name.symbol && known.field == name.field && known.isReceiver == name.isReceiver
		}) {
		return
	}

	name.value = objectOf(shapedObject(inner, text))
	prover.followed = append(prover.followed, name)
	prover.recordBorrowed(text, inner, name.value)
}

// followFields follows the fields of the object that a method is called on: whoever
// has the object relies on their types when the method is done.
func (prover *prover) followFields(code []*shimast.Node) {
	this := thisIn(code)
	if this == nil {
		return
	}

	analyzer := prover.analyzer

	receiver := &followedName{symbol: nil, field: nil, value: unknownValue(), isReceiver: true}
	prover.follow(receiver, prover.typeOfThis(this), "this")

	for _, field := range shimchecker.Checker_getPropertiesOfType(
		analyzer.checker, analyzer.checker.GetTypeAtLocation(this)) {
		declaration := field.ValueDeclaration()
		if declaration == nil || declaration.Name() == nil {
			continue
		}

		name := &followedName{symbol: nil, field: declaration, value: unknownValue(), isReceiver: false}
		text := nodeText(sourceFileOf(declaration), declaration.Name())
		prover.follow(name, analyzer.memberType(field), "field "+text)
	}
}

// thisIn is a use of this in the code of a function, or nil. An arrow function has the
// this of the function around it.
func thisIn(code []*shimast.Node) *shimast.Node {
	for _, part := range code {
		if part == nil {
			continue
		}

		if found := thisInside(part); found != nil {
			return found
		}
	}

	return nil
}

func thisInside(node *shimast.Node) *shimast.Node {
	if node.Kind == shimast.KindThisKeyword {
		return node
	}

	if shimast.IsFunctionLike(node) && node.Kind != shimast.KindArrowFunction || isClass(node) {
		return nil
	}

	var found *shimast.Node

	node.ForEachChild(func(child *shimast.Node) bool {
		found = thisInside(child)

		return found != nil
	})

	return found
}

// eachName visits every name of an object that the function knows or follows.
func (prover *prover) eachName(visit func(name *followedName)) {
	for symbol, current := range prover.state.entries() {
		visit(&followedName{symbol: symbol, field: nil, value: current, isReceiver: false})
	}

	for _, name := range prover.followed {
		visit(name)
	}
}

// canBe reports whether an expression can give an object that a name holds, or a
// part of it.
func (prover *prover) canBe(source *shimast.Node, name *followedName) bool {
	if name.isReceiver {
		return prover.canBeThis(source)
	}

	if name.field == nil {
		return prover.valueGroups().canBe(source, name.symbol) || prover.canBeCaught(source, name.symbol)
	}

	if read, found := prover.analyzer.readFromThis(source); found {
		return read == nil || read == name.field
	}

	return prover.valueGroups().canBeReceiver(source)
}

// canBeThis reports whether an expression can give the object that the function is called on,
// and not one of its fields, which are followed on their own.
func (prover *prover) canBeThis(source *shimast.Node) bool {
	source = skipOuter(source)

	switch source.Kind {
	case shimast.KindThisKeyword:
		return true
	case shimast.KindIdentifier:
		return prover.canNameBeThis(source)
	default:
	}

	if givers, known := prover.giversOf(source); known {
		return slices.ContainsFunc(givers, prover.canPartBeThis)
	}

	if isMemberAccess(source) && prover.readsField(source) {
		return false
	}

	return prover.canReachThis(source)
}

// canReachThis is canBeThis for an expression that does not show what gives its value. An arrow
// function has the this of the function around it, which the groups of its values do not know.
func (prover *prover) canReachThis(source *shimast.Node) bool {
	if prover.scope == nil || prover.scope.Kind != shimast.KindArrowFunction {
		return prover.valueGroups().canBeReceiver(source)
	}

	if isMemberAccess(source) {
		_, isRead := prover.analyzer.readFromThis(source)

		return isRead
	}

	whole := valueSource{expression: source, isPresent: false}

	return slices.ContainsFunc(prover.sourcesIn(whole, map[*shimast.Node]bool{}), func(given valueSource) bool {
		return given.expression.Kind == shimast.KindThisKeyword
	})
}

// giversOf are the parts of an expression that alone can give what it gives, and false when the
// expression does not show them.
func (prover *prover) giversOf(source *shimast.Node) ([]*shimast.Node, bool) {
	switch source.Kind {
	case shimast.KindConditionalExpression:
		either := source.AsConditionalExpression()

		return []*shimast.Node{either.WhenTrue, either.WhenFalse}, true
	case shimast.KindBinaryExpression:
		binary := source.AsBinaryExpression()

		return []*shimast.Node{binary.Left, binary.Right}, slices.Contains([]shimast.Kind{
			shimast.KindBarBarToken, shimast.KindAmpersandAmpersandToken, shimast.KindQuestionQuestionToken,
		}, binary.OperatorToken.Kind)
	case shimast.KindArrayLiteralExpression:
		return source.Elements(), true
	case shimast.KindObjectLiteralExpression:
		return source.Properties(), true
	case shimast.KindCallExpression:
		if prover.givesPartOfOperands(source) {
			return append(slices.Clone(source.Arguments()), calleeOf(source).Expression()), true
		}
	default:
	}

	return nil, false
}

// readsField reports whether an access reads this through a field. The get of a class is none,
// because it can return this itself.
func (prover *prover) readsField(access *shimast.Node) bool {
	field, isField := prover.analyzer.readFromThis(access)

	return isField && (field == nil || field.Kind != shimast.KindGetAccessor)
}

// canPartBeThis is canBeThis for a part of a literal. { ...this } is a copy, and what it shares
// with this are fields.
func (prover *prover) canPartBeThis(part *shimast.Node) bool {
	switch part.Kind {
	case shimast.KindSpreadAssignment:
		copied := skipOuter(part.Expression())

		return copied.Kind != shimast.KindThisKeyword && prover.canBeThis(copied)
	case shimast.KindSpreadElement:
		return prover.canBeThis(part.Expression())
	case shimast.KindOmittedExpression:
		return false
	case shimast.KindPropertyAssignment:
		return prover.canBeThis(part.Initializer())
	case shimast.KindShorthandPropertyAssignment:
		return prover.canNameBeThis(part.Name())
	case shimast.KindMethodDeclaration, shimast.KindGetAccessor, shimast.KindSetAccessor:
		return prover.canReachThis(part.Parent)
	default:
		return prover.canBeThis(part)
	}
}

// canNameBeThis is canBeThis for the name of a variable.
func (prover *prover) canNameBeThis(name *shimast.Node) bool {
	symbol := prover.analyzer.valueSymbol(name)

	if symbol != nil && symbol.ValueDeclaration() != nil && prover.hasDefaultOfThis(symbol) {
		return true
	}

	from := valueNamedBy(symbol)
	if from == nil || within(name, symbol.ValueDeclaration()) {
		return prover.canReachThis(name)
	}

	if skipOuter(from).Kind == shimast.KindThisKeyword && namesField(symbol) {
		field, _ := prover.analyzer.fieldOfPattern(symbol)

		return field != nil && field.Kind == shimast.KindGetAccessor && prover.canReachThis(name)
	}

	return prover.canBeThis(from)
}

// namesField reports whether a name stands in the pattern of a declaration that reads the
// fields of an object: const { item } = this.
func namesField(symbol *shimast.Symbol) bool {
	pattern := patternAround(symbol)

	return pattern != nil && pattern.Kind == shimast.KindObjectBindingPattern && sourceOfPattern(pattern) != nil
}

// givesPartOfOperands reports whether a call is one of a method of the library that runs no code
// of the project, as this.items.get("a"): it can only give what its object or its arguments hold.
func (prover *prover) givesPartOfOperands(call *shimast.Node) bool {
	callee := calleeOf(call)

	return isMemberAccess(callee) && prover.callsStandardLibrary(call) &&
		!prover.analyzer.isCallable(callee.Expression()) &&
		!slices.ContainsFunc(call.Arguments(), prover.analyzer.isCallable)
}

// hasDefaultOfThis reports whether this is the default value of a name of a pattern, or of a
// pattern around it: const { item = this } = properties.
func (prover *prover) hasDefaultOfThis(symbol *shimast.Symbol) bool {
	current := symbol.ValueDeclaration()
	for current.Kind == shimast.KindBindingElement {
		if fallback := current.Initializer(); fallback != nil && prover.canBeThis(fallback) {
			return true
		}

		current = current.Parent.Parent
	}

	return false
}

// isThisItself reports whether an expression is this, under its own type.
func isThisItself(expression *shimast.Node) bool {
	return skipOuter(expression).Kind == shimast.KindThisKeyword && outerAssertion(expression) == nil
}

// valueNamedBy is the expression that a constant or a name of its pattern reads, or the one that
// the loop goes through that declares it, or nil.
func valueNamedBy(symbol *shimast.Symbol) *shimast.Node {
	if symbol == nil || symbol.ValueDeclaration() == nil {
		return nil
	}

	declaration := symbol.ValueDeclaration()
	if pattern := patternAround(symbol); pattern != nil {
		declaration = pattern.Parent
	}

	if declaration.Kind != shimast.KindVariableDeclaration || !isConstantDeclaration(declaration) {
		return nil
	}

	if loop := declaration.Parent.Parent; loop.Kind == shimast.KindForOfStatement {
		return loop.Expression()
	}

	return declaration.Initializer()
}

// readFromThis is the declaration of the field that an expression reads this through,
// or nil when it can be any of them, and whether it reads this at all.
func (analyzer *Analyzer) readFromThis(expression *shimast.Node) (*shimast.Node, bool) {
	var read *shimast.Node

	expression = skipOuter(expression)
	for isMemberAccess(expression) {
		read, expression = expression, skipOuter(expression.Expression())
	}

	switch {
	case expression.Kind == shimast.KindIdentifier:
		return analyzer.fieldOfPattern(analyzer.valueSymbol(expression))
	case expression.Kind != shimast.KindThisKeyword:
		return nil, false
	case read == nil || read.Kind != shimast.KindPropertyAccessExpression:
		return nil, true
	default:
		return declarationOf(analyzer.valueSymbol(read.Name())), true
	}
}

func declarationOf(symbol *shimast.Symbol) *shimast.Node {
	if symbol == nil {
		return nil
	}

	return symbol.ValueDeclaration()
}

// fieldOfPattern is readFromThis for a name of a pattern: const { item } = this.
func (analyzer *Analyzer) fieldOfPattern(symbol *shimast.Symbol) (*shimast.Node, bool) {
	pattern := patternAround(symbol)
	if pattern == nil || symbol.ValueDeclaration().Parent != pattern ||
		pattern.Parent.Kind != shimast.KindVariableDeclaration || !isConstantDeclaration(pattern.Parent) {
		return nil, false
	}

	source := sourceOfPattern(pattern)
	if source == nil || skipOuter(source).Kind != shimast.KindThisKeyword {
		return nil, false
	}

	name, named := analyzer.propertyName(keyOfPart(symbol.ValueDeclaration()))
	if !named || symbol.ValueDeclaration().AsBindingElement().DotDotDotToken != nil {
		return nil, true
	}

	return declarationOf(analyzer.checker.GetPropertyOfType(analyzer.checker.GetTypeAtLocation(source), name)), true
}
