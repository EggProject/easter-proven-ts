package analyze

import (
	"cmp"
	"slices"
	"strconv"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// isArrayPattern reports whether a node is an array pattern: that of a declaration, or an array
// literal that an assignment writes.
func isArrayPattern(node *shimast.Node) bool {
	return node.Kind == shimast.KindArrayBindingPattern ||
		node.Kind == shimast.KindArrayLiteralExpression && isAssignmentTarget(node)
}

// patternReading is the array pattern that reads the value of a declaration or of an
// assignment, or nil.
func patternReading(value *shimast.Node) *shimast.Node {
	pattern := value.Parent.Name()

	if parent := value.Parent; parent.Kind == shimast.KindBinaryExpression {
		expression := parent.AsBinaryExpression()
		if expression.OperatorToken.Kind != shimast.KindEqualsToken || expression.Right != value {
			return nil
		}

		pattern = skipOuter(expression.Left)
	}

	if pattern == nil || !isArrayPattern(pattern) {
		return nil
	}

	return pattern
}

// countsPattern notes the check for a pattern with a rest element that reads an
// expression, or the pattern itself where an outer one or a parameter gives the value.
func (search *traversalSearch) countsPattern(pattern, read *shimast.Node, guard stepGuard) bool {
	if pattern == nil {
		return false
	}

	elements := pattern.ElementList().Nodes

	guard.isCopied = !slices.ContainsFunc(elements, runsInPattern)
	if !guard.isCopied {
		guard.lead = len(elements) - singleArgument
	}

	switch {
	case read != pattern && isOnlyReader(pattern):
		return noteCount(search.analyzer.guards.steps, read, guard)
	case pattern.Kind == shimast.KindArrayLiteralExpression:
		return search.countsTarget(pattern, read, guard)
	default:
		return search.countsMoved(pattern, guard)
	}
}

// isOnlyReader reports whether nothing but the pattern reads the value of its declaration
// or its assignment. The value of an assignment in an expression is the value itself.
func isOnlyReader(pattern *shimast.Node) bool {
	return pattern.Kind == shimast.KindArrayBindingPattern ||
		withOuter(withOuter(pattern).Parent).Parent.Kind == shimast.KindExpressionStatement
}

// countsTarget notes the check for a pattern of an assignment that gets another value than
// the rest of the expression. It moves into a function, which cannot wait for the code
// around it.
func (search *traversalSearch) countsTarget(pattern, read *shimast.Node, guard stepGuard) bool {
	if holdsPause(pattern) || read == pattern && !search.analyzer.givesCollection(pattern) {
		return false
	}

	if read != guard.held && read != pattern {
		guard.limit = strconv.Itoa(longestArray)
	}

	return noteCount(search.analyzer.guards.steps, pattern, guard)
}

// givesCollection reports whether every value that a pattern inside another one gets is a list,
// a Set, a Map, a text or a typed array, which have a size. The type of the pattern itself is that
// of its targets and says nothing about it.
func (analyzer *Analyzer) givesCollection(pattern *shimast.Node) bool {
	holdsOnlyCollections := func(current *shimchecker.Type) bool {
		constituents := analyzer.constituentsOf(current)

		return len(constituents) > settings.EmptyLength && all(constituents, func(part *shimchecker.Type) bool {
			return analyzer.collectionOf(part) != noCollection
		})
	}

	if assignment := withOuter(pattern).Parent; isPlainAssignment(assignment) && isDefaultInPattern(assignment) &&
		!holdsOnlyCollections(analyzer.checker.GetTypeAtLocation(assignment.AsBinaryExpression().Right)) {
		return false
	}

	return holdsOnlyCollections(analyzer.typeGivenTo(pattern))
}

// typeGivenTo is the type of the value that a pattern of an assignment takes apart, or nil when
// that is not known.
func (analyzer *Analyzer) typeGivenTo(pattern *shimast.Node) *shimchecker.Type {
	part := withOuter(pattern)
	if isPlainAssignment(part.Parent) && isDefaultInPattern(part.Parent) {
		part = withOuter(part.Parent)
	} else if value := assignedValue(part); value != nil {
		return analyzer.checker.GetTypeAtLocation(value)
	}

	switch around := part.Parent; around.Kind {
	case shimast.KindPropertyAssignment:
		return analyzer.typeOfField(analyzer.typeGivenTo(around.Parent), around.Name())
	case shimast.KindForOfStatement:
		return analyzer.elementOfList(analyzer.checker.GetTypeAtLocation(around.Expression()))
	case shimast.KindArrayLiteralExpression:
		return analyzer.elementOfList(analyzer.typeGivenTo(around))
	default:
		return nil
	}
}

// elementOfList is the type of an element of a list, or nil when the type can be no list.
func (analyzer *Analyzer) elementOfList(list *shimchecker.Type) *shimchecker.Type {
	if list == nil || !analyzer.isAlwaysList(list) {
		return nil
	}

	return analyzer.checker.GetNumberIndexType(list)
}

// typeOfField is the type of a field of a type, or nil when that is not known.
func (analyzer *Analyzer) typeOfField(owner *shimchecker.Type, name *shimast.Node) *shimchecker.Type {
	if owner == nil || name.Kind != shimast.KindIdentifier && name.Kind != shimast.KindStringLiteral {
		return nil
	}

	field := analyzer.checker.GetPropertyOfType(owner, name.Text())
	if field == nil {
		return nil
	}

	return analyzer.checker.GetTypeOfSymbol(field)
}

// countsMoved notes the check for a pattern of a declaration that moves behind it.
func (search *traversalSearch) countsMoved(pattern *shimast.Node, guard stepGuard) bool {
	guards := search.analyzer.guards

	declaration := movingDeclaration(pattern)
	if declaration == nil || !search.analyzer.canRunBehind(pattern, declaration) {
		return false
	}

	if !slices.Contains(guards.moved[declaration], pattern) {
		guards.moved[declaration] = append(guards.moved[declaration], pattern)
	}

	return noteCount(guards.steps, pattern, guard)
}

// runsInPattern reports whether an element of an array pattern can run code before the
// next element is read: a default value, a pattern in it, or a target that is no variable.
func runsInPattern(element *shimast.Node) bool {
	switch element.Kind {
	case shimast.KindBindingElement:
		return element.Initializer() != nil || element.Name() != nil && element.Name().Kind != shimast.KindIdentifier
	case shimast.KindSpreadElement:
		return skipOuter(element.Expression()).Kind != shimast.KindIdentifier
	case shimast.KindOmittedExpression:
		return false
	default:
		return skipOuter(element).Kind != shimast.KindIdentifier
	}
}

// movingDeclaration is what a pattern can stand behind: the declaration of a variable,
// the for...of statement that declares it, or the function of a parameter, or nil.
func movingDeclaration(pattern *shimast.Node) *shimast.Node {
	declaration := declarationOfPattern(pattern)

	switch declaration.Kind {
	case shimast.KindParameter:
		return movingFunction(declaration.Parent)
	case shimast.KindVariableDeclaration:
		if declaration.Initializer() != nil {
			return declaration
		}

		if loop := declaration.Parent.Parent; loop.Kind == shimast.KindForOfStatement {
			return loop
		}
	default:
	}

	return nil
}

// movingFunction is a function whose parameters can move their patterns, or nil. A
// generator runs its body later than its parameters, and a function around a body cannot
// wait for it.
func movingFunction(function *shimast.Node) *shimast.Node {
	if movesIntoBody(function) && (makesGenerator(function) ||
		function.Body().Kind != shimast.KindBlock && holdsPause(function.Body())) {
		return nil
	}

	return function
}

// movesIntoBody reports whether the patterns in the parameters of a function have to
// stand at the start of its body, because it cannot get one more parameter: a setter has
// one, and nothing stands behind a rest parameter.
func movesIntoBody(function *shimast.Node) bool {
	return function.Kind == shimast.KindSetAccessor || slices.ContainsFunc(function.Parameters(), isRestParameter)
}

// declarationOfPattern is the parameter or the variable whose pattern holds another one.
func declarationOfPattern(pattern *shimast.Node) *shimast.Node {
	declaration := pattern.Parent
	for declaration.Kind == shimast.KindBindingElement {
		declaration = declaration.Parent.Parent
	}

	return declaration
}

// canRunBehind reports whether a pattern reads the same and gives the same when it runs
// behind its declaration: no code behind it there runs anything or names its variables.
func (analyzer *Analyzer) canRunBehind(pattern, declaration *shimast.Node) bool {
	names := map[string]bool{}
	addDeclaredNames(names, pattern)

	around := declarationOfPattern(pattern)
	for node := pattern; node != around && node.Parent != around; node = node.Parent {
		if !analyzer.staysQuietBehind(node, names) {
			return false
		}
	}

	return !shimast.IsFunctionLike(declaration) ||
		!slices.ContainsFunc(declaration.Parameters(), func(parameter *shimast.Node) bool {
			return parameter.End() > around.End() && !analyzer.staysQuiet(parameter, names)
		})
}

// staysQuietBehind reports whether the parts behind a node, in the same part of a
// declaration, stay quiet. The default value of the pattern itself runs before it.
func (analyzer *Analyzer) staysQuietBehind(node *shimast.Node, names map[string]bool) bool {
	isQuiet := node.Parent.Kind != shimast.KindArrayBindingPattern || !analyzer.runsIterator(node.Parent)

	if !isQuiet {
		return false
	}

	node.Parent.ForEachChild(func(part *shimast.Node) bool {
		isQuiet = part.End() <= node.End() || part == defaultValueOf(node.Parent) || analyzer.staysQuiet(part, names)

		return !isQuiet
	})

	return isQuiet
}

// defaultValueOf is the default value of a parameter or of a part of a pattern, or nil.
func defaultValueOf(part *shimast.Node) *shimast.Node {
	if part.Kind == shimast.KindBindingElement || part.Kind == shimast.KindParameter ||
		part.Kind == shimast.KindVariableDeclaration {
		return part.Initializer()
	}

	return nil
}

// addDeclaredNames adds the names of the variables that a pattern declares.
func addDeclaredNames(names map[string]bool, pattern *shimast.Node) {
	for _, element := range pattern.ElementList().Nodes {
		switch name := element.Name(); {
		case name == nil:
		case name.Kind == shimast.KindIdentifier:
			names[name.Text()] = true
		default:
			addDeclaredNames(names, name)
		}
	}
}

// staysQuiet reports whether a part of a declaration runs no code of the program that could see
// when a pattern in front of it is read: a default value, a computed name, the iterator of an
// object, or the getter of a field that the part reads.
func (analyzer *Analyzer) staysQuiet(part *shimast.Node, names map[string]bool) bool {
	if isTypeNode(part) {
		return true
	}

	value := defaultValueOf(part)
	if part.Kind == shimast.KindComputedPropertyName {
		value = part.Expression()
	}

	if analyzer.readsWithCode(part) || value != nil && !analyzer.isQuietValue(value, names) {
		return false
	}

	isQuiet := true

	part.ForEachChild(func(inner *shimast.Node) bool {
		if inner != value {
			isQuiet = analyzer.staysQuiet(inner, names)
		}

		return !isQuiet
	})

	return isQuiet
}

// readsWithCode reports whether a part of a pattern can read its value with code of the
// program: an iterator or an accessor.
func (analyzer *Analyzer) readsWithCode(part *shimast.Node) bool {
	return part.Kind == shimast.KindArrayBindingPattern && analyzer.runsIterator(part) || analyzer.runsGetter(part)
}

// runsGetter reports whether a part of an object pattern can run an accessor of the program. A
// rest element reads every field, and a computed name can be each of them.
func (analyzer *Analyzer) runsGetter(part *shimast.Node) bool {
	if part.Kind != shimast.KindBindingElement || part.Parent.Kind != shimast.KindObjectBindingPattern {
		return false
	}

	name := cmp.Or(part.AsBindingElement().PropertyName, part.Name())
	if part.AsBindingElement().DotDotDotToken != nil || name.Kind == shimast.KindComputedPropertyName {
		accessors, isKnown := analyzer.accessorsOf(part.Parent, part.Parent)

		return !isKnown || len(accessors) > settings.EmptyLength
	}

	return len(analyzer.accessorsNamed(name.Text(), readAccess, part.Parent)) > settings.EmptyLength
}

// isQuietValue reports whether an expression runs no code, assigns nothing and reads none of the names.
func (analyzer *Analyzer) isQuietValue(value *shimast.Node, names map[string]bool) bool {
	value = skipOuter(value)
	if value.Kind == shimast.KindArrayLiteralExpression || value.Kind == shimast.KindObjectLiteralExpression {
		isEmpty := true

		value.ForEachChild(func(*shimast.Node) bool {
			isEmpty = false

			return true
		})

		return isEmpty
	}

	return analyzer.runsNoOtherCode(value) && !holdsOutsideFunctions(value, func(node *shimast.Node) bool {
		return isAssignment(node) || node.Kind == shimast.KindIdentifier && names[node.Text()]
	})
}
