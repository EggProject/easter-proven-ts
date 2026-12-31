package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// Two names of a pattern that reads the result of a call can stand for one
// object, unless every function the call can run returns a literal in which one
// of the two parts is an object made there that nothing else holds:
//
//	return { first: item, second: { price: 1 } };

// separateNames are the names of a pattern and the values each of them can get.
type separateNames struct {
	analyzer *Analyzer
	values   map[*shimast.Node][]*shimast.Node
	// function is the function that returns the values, and results are all
	// expressions it returns.
	function *shimast.Node
	results  []*shimast.Node
}

// givesSeparate reports whether two names of a pattern get two objects that
// share no part, whatever function the call runs whose result the pattern reads.
func (analyzer *Analyzer) givesSeparate(pattern, first, second *shimast.Node) bool {
	source := sourceOfPattern(pattern)
	if analyzer.madeApart(source, pattern, first, second) {
		return true
	}

	functions := analyzer.functionsRead(source)

	return len(functions) > settings.EmptyLength && !slices.ContainsFunc(functions, func(function *shimast.Node) bool {
		return !analyzer.returnsSeparate(function, pattern, first, second)
	})
}

// sourceOfPattern is the expression a whole pattern reads, or nil when it is
// none that stands there: a part of a pattern, a parameter, the head of a loop.
func sourceOfPattern(pattern *shimast.Node) *shimast.Node {
	parent := pattern.Parent
	for parent != nil && parent.Kind == shimast.KindParenthesizedExpression {
		parent = parent.Parent
	}

	switch {
	case parent == nil:
		return nil
	case parent.Kind == shimast.KindVariableDeclaration:
		return parent.Initializer()
	case parent.Kind == shimast.KindBinaryExpression && skipOuter(parent.AsBinaryExpression().Left) == pattern:
		return parent.AsBinaryExpression().Right
	default:
		return nil
	}
}

// madeApart reports whether two names of a pattern read what two expressions of
// one list give, each of them a value of its own, as two constants would be:
//
//	const [items, names] = await Promise.all([loadItems(), loadNames()]);
func (analyzer *Analyzer) madeApart(source, pattern, first, second *shimast.Node) bool {
	list := analyzer.listAwaited(source)
	if list == nil || pattern.Kind != shimast.KindArrayBindingPattern &&
		pattern.Kind != shimast.KindArrayLiteralExpression {
		return false
	}

	read, others := valuesReadBy(pattern, list, first), valuesReadBy(pattern, list, second)

	return len(read) > settings.EmptyLength && len(others) > settings.EmptyLength &&
		all(slices.Concat(read, others), makesValue) &&
		!slices.ContainsFunc(read, func(value *shimast.Node) bool { return slices.Contains(others, value) })
}

// listAwaited is the list in brackets whose values an expression gives, also
// through Promise.all, or nil.
func (analyzer *Analyzer) listAwaited(source *shimast.Node) *shimast.Node {
	if source == nil {
		return nil
	}

	source = skipOuter(source)
	if source.Kind == shimast.KindAwaitExpression {
		source = analyzer.listOfPromises(skipOuter(source.Expression()))
	}

	if source == nil || source.Kind != shimast.KindArrayLiteralExpression ||
		slices.ContainsFunc(source.Elements(), isSpread) {
		return nil
	}

	return source
}

// listOfPromises is what a call of Promise.all gets, or nil for another
// expression.
func (analyzer *Analyzer) listOfPromises(call *shimast.Node) *shimast.Node {
	if call.Kind != shimast.KindCallExpression {
		return nil
	}

	arguments, found := analyzer.promiseMethod(call, allMethod)
	if !found || len(arguments) != singleArgument {
		return nil
	}

	return skipOuter(arguments[settings.FirstElement])
}

// valuesReadBy are the elements of a list that the part of a pattern with a name
// in it reads: one, or with a rest all that are left.
func valuesReadBy(pattern, list, name *shimast.Node) []*shimast.Node {
	values := list.Elements()

	for index, part := range pattern.Elements() {
		if index >= len(values) {
			return nil
		}

		isRest := isSpread(part) ||
			part.Kind == shimast.KindBindingElement && part.AsBindingElement().DotDotDotToken != nil

		switch {
		case !within(name, part):
		case isRest:
			return values[index:]
		default:
			return []*shimast.Node{values[index]}
		}
	}

	return nil
}

// makesValue reports whether an expression is a call or a literal: what it gives
// is no other name of a variable, whose holders the pattern would have.
func makesValue(expression *shimast.Node) bool {
	expression = skipOuter(expression)
	if expression.Kind == shimast.KindAwaitExpression {
		expression = skipOuter(expression.Expression())
	}

	switch expression.Kind {
	case shimast.KindCallExpression, shimast.KindNewExpression, shimast.KindArrayLiteralExpression,
		shimast.KindObjectLiteralExpression:
		return true
	default:
		return false
	}
}

// functionsRead are the functions whose result an expression is, or nil when
// one of them is not known.
func (analyzer *Analyzer) functionsRead(source *shimast.Node) []*shimast.Node {
	if source == nil {
		return nil
	}

	source = skipOuter(source)
	if source.Kind == shimast.KindAwaitExpression {
		source = skipOuter(source.Expression())
	}

	if source.Kind != shimast.KindCallExpression {
		return nil
	}

	callee := skipOuter(calleeOf(source))
	if isMemberAccess(callee) {
		return analyzer.functionsOfMember(callee)
	}

	if function := analyzer.functionValue(callee); function != nil {
		return []*shimast.Node{function}
	}

	return nil
}

// functionsOfMember are the functions of the project that a member can run by
// its name (effectsOfMember), or nil when one of them is not known.
func (analyzer *Analyzer) functionsOfMember(callee *shimast.Node) []*shimast.Node {
	name, known := analyzer.accessedName(callee)
	if !known || isNumbered(name) || analyzer.namesVariable(callee) {
		return nil
	}

	functions := []*shimast.Node{}

	if analyzer.isAnyCalled(name, callee, func(member memberFunction) bool {
		functions = append(functions, member.declaration)

		return member.declaration == nil
	}) {
		return nil
	}

	return functions
}

// returnsSeparate reports whether every result of a function gives two names of
// a pattern two objects that share no part.
func (analyzer *Analyzer) returnsSeparate(function, pattern, first, second *shimast.Node) bool {
	if !shimast.IsFunctionLike(function) || !analyzer.visibleBody(function) || isGenerator(function) {
		return false
	}

	names := &separateNames{
		analyzer: analyzer, function: function, results: returnedExpressions(function), values: nil,
	}

	return !slices.ContainsFunc(names.results, func(result *shimast.Node) bool {
		names.values = map[*shimast.Node][]*shimast.Node{}

		return !names.read(pattern, result) || !names.areSeparate(first, second, result)
	})
}

// returnedExpressions are all expressions a function returns.
func returnedExpressions(function *shimast.Node) []*shimast.Node {
	if function.Body().Kind != shimast.KindBlock {
		return []*shimast.Node{function.Body()}
	}

	var results []*shimast.Node

	var visit func(node *shimast.Node) bool

	visit = func(node *shimast.Node) bool {
		if node.Kind == shimast.KindReturnStatement && node.Expression() != nil {
			results = append(results, node.Expression())
		}

		return !shimast.IsFunctionLike(node) && node.ForEachChild(visit)
	}
	function.Body().ForEachChild(visit)

	return results
}

// areSeparate reports whether one of any two values of the names is a new
// object that nothing else holds.
func (names *separateNames) areSeparate(first, second, result *shimast.Node) bool {
	for _, one := range names.values[first] {
		for _, other := range names.values[second] {
			if !names.isAlone(one, result) && !names.isAlone(other, result) {
				return false
			}
		}
	}

	return true
}

// read finds the value each name of a pattern gets from an expression, and
// reports whether it is a literal that shows all of them.
func (names *separateNames) read(pattern, value *shimast.Node) bool {
	pattern = skipOuter(pattern)

	switch pattern.Kind {
	case shimast.KindIdentifier:
		names.values[pattern] = append(names.values[pattern], value)

		return true
	case shimast.KindObjectBindingPattern, shimast.KindObjectLiteralExpression:
		return names.readProperties(pattern, skipOuter(value))
	case shimast.KindArrayBindingPattern, shimast.KindArrayLiteralExpression:
		return names.readElements(pattern, skipOuter(value))
	case shimast.KindOmittedExpression:
		return true
	default:
		return false
	}
}

// patternPart is one part of a pattern: where it goes, the name of the property
// it reads, or that it reads all others.
type patternPart struct {
	target *shimast.Node
	name   string
	rest   bool
}

// partOf reads one part of a pattern of properties. It is not known when it has
// a default value, or a name that is not written there.
func (names *separateNames) partOf(part *shimast.Node) (patternPart, bool) {
	switch part.Kind {
	case shimast.KindBindingElement:
		if part.AsBindingElement().DotDotDotToken != nil {
			return patternPart{target: part.Name(), name: "", rest: true}, true
		}

		key := part.PropertyName()
		if key == nil {
			key = part.Name()
		}

		name, known := names.analyzer.nameWritten(key)

		return patternPart{target: part.Name(), name: name, rest: false}, known && part.Initializer() == nil
	case shimast.KindShorthandPropertyAssignment:
		return patternPart{target: part.Name(), name: nameText(part.Name()), rest: false},
			part.AsShorthandPropertyAssignment().ObjectAssignmentInitializer == nil
	case shimast.KindPropertyAssignment:
		name, known := names.analyzer.nameWritten(part.Name())

		return patternPart{target: part.Initializer(), name: name, rest: false}, known
	case shimast.KindSpreadAssignment:
		return patternPart{target: part.Expression(), name: "", rest: true}, true
	default:
		return patternPart{target: nil, name: "", rest: false}, false
	}
}

// partsOfPattern are the elements or the properties of a pattern, and nothing for another target.
func partsOfPattern(pattern *shimast.Node) []*shimast.Node {
	switch pattern.Kind {
	case shimast.KindArrayBindingPattern, shimast.KindObjectBindingPattern, shimast.KindArrayLiteralExpression:
		return pattern.Elements()
	case shimast.KindObjectLiteralExpression:
		return pattern.Properties()
	default:
		return nil
	}
}

// readProperties reads a pattern in braces from a literal.
func (names *separateNames) readProperties(pattern, value *shimast.Node) bool {
	fields, known := names.fieldsOf(value)
	if !known {
		return false
	}

	taken := map[string]bool{}

	for _, element := range partsOfPattern(pattern) {
		part, readable := names.partOf(element)
		if !readable || !names.readProperty(part, fields, taken) {
			return false
		}

		taken[part.name] = true
	}

	return true
}

// readProperty reads one part of a pattern in braces; taken are the fields that
// the parts before it read, which a rest does not get.
func (names *separateNames) readProperty(
	part patternPart, fields map[string]*shimast.Node, taken map[string]bool,
) bool {
	if !part.rest {
		return fields[part.name] == nil || names.read(part.target, fields[part.name])
	}

	for name, field := range fields {
		if !taken[name] {
			names.values[part.target] = append(names.values[part.target], field)
		}
	}

	return true
}

// fieldsOf are the values of an object literal by their names, or false when it
// is another expression or does not show each of them.
func (names *separateNames) fieldsOf(literal *shimast.Node) (map[string]*shimast.Node, bool) {
	if literal.Kind != shimast.KindObjectLiteralExpression {
		return nil, false
	}

	fields := map[string]*shimast.Node{}

	for _, property := range literal.Properties() {
		name, known := names.analyzer.nameWrittenIn(property)

		switch {
		case known && property.Kind == shimast.KindPropertyAssignment:
			fields[name] = property.Initializer()
		case known && property.Kind == shimast.KindShorthandPropertyAssignment:
			fields[name] = property.Name()
		default:
			return nil, false
		}
	}

	return fields, true
}

// readElements reads a pattern in brackets from a literal.
func (names *separateNames) readElements(pattern, value *shimast.Node) bool {
	if value.Kind != shimast.KindArrayLiteralExpression || slices.ContainsFunc(value.Elements(), isSpread) {
		return false
	}

	for index, element := range pattern.Elements() {
		if index < len(value.Elements()) && !names.readElement(element, value.Elements()[index:]) {
			return false
		}
	}

	return true
}

// readElement reads one part of a pattern in brackets; values are the elements
// from its place on.
func (names *separateNames) readElement(element *shimast.Node, values []*shimast.Node) bool {
	target, rest := element, isSpread(element)

	switch {
	case rest:
		target = element.Expression()
	case element.Kind == shimast.KindBindingElement:
		target, rest = element.Name(), element.AsBindingElement().DotDotDotToken != nil
	default:
	}

	switch {
	case target == nil:
		return true
	case rest:
		names.values[target] = values

		return true
	default:
		return (target == element || element.Initializer() == nil) && names.read(target, values[settings.FirstElement])
	}
}

// isAlone reports whether an expression in a result gives an object that is
// made there, or in a constant of the function, and that nothing else holds or
// is a part of.
func (names *separateNames) isAlone(value, result *shimast.Node) bool {
	value = skipOuter(value)

	switch {
	case !names.analyzer.isReference(value):
		return true
	case value.Kind == shimast.KindIdentifier:
		return names.isOnlyThere(value, result)
	case value.Kind == shimast.KindArrayLiteralExpression:
		return !slices.ContainsFunc(value.Elements(), func(element *shimast.Node) bool {
			return isSpread(element) || !names.isAlone(element, result)
		})
	}

	fields, known := names.fieldsOf(value)
	for _, field := range fields {
		known = known && names.isAlone(field, result)
	}

	return known
}

// isOnlyThere reports whether the object of a constant of the function is new,
// and every other place that names the constant reads or writes a value of it
// that is no object. The places in other results do not count: one call gives
// one result.
func (names *separateNames) isOnlyThere(name, result *shimast.Node) bool {
	symbol := names.analyzer.valueSymbol(name)
	if symbol == nil || !isConstant(symbol) {
		return false
	}

	declaration := symbol.ValueDeclaration()
	if declaration.Initializer() == nil || declaration.Name().Kind != shimast.KindIdentifier ||
		enclosingFunction(declaration) != names.function || !names.isAlone(declaration.Initializer(), result) {
		return false
	}

	return !names.isHeld(names.function.Body(), &soleUse{name: name, result: result, symbol: symbol})
}

// soleUse is the only place that may hold the object of a constant: a name in a
// result.
type soleUse struct {
	name   *shimast.Node
	result *shimast.Node
	symbol *shimast.Symbol
}

// isHeld reports whether another place of a node can hold the object, too.
func (names *separateNames) isHeld(node *shimast.Node, sole *soleUse) bool {
	if node != sole.result && slices.Contains(names.results, node) {
		return false
	}

	if node.Kind == shimast.KindIdentifier && node != sole.name && !isDeclarationName(node) &&
		names.analyzer.valueSymbol(node) == sole.symbol {
		access := node.Parent

		return !isMemberAccess(access) || access.Expression() != node || isCallee(access) ||
			names.analyzer.isReference(access)
	}

	return node.ForEachChild(func(child *shimast.Node) bool { return names.isHeld(child, sole) })
}
