package analyze

import (
	"slices"
	"strconv"

	shimast "github.com/microsoft/typescript-go/shim/ast"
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
	if holdsPause(pattern) {
		return false
	}

	if read != guard.held && read != pattern {
		guard.limit = strconv.Itoa(longestArray)
	}

	return noteCount(search.analyzer.guards.steps, pattern, guard)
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
	declaration := declarationAround(pattern)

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

// declarationAround is the parameter or the variable whose pattern holds another one.
func declarationAround(pattern *shimast.Node) *shimast.Node {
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

	around := declarationAround(pattern)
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
	isQuiet := true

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

// staysQuiet reports whether the default values and the computed names of a part of a
// declaration run no code that could see when a pattern in front of it is read.
func (analyzer *Analyzer) staysQuiet(part *shimast.Node, names map[string]bool) bool {
	if isTypeNode(part) {
		return true
	}

	value := defaultValueOf(part)
	if part.Kind == shimast.KindComputedPropertyName {
		value = part.Expression()
	}

	if value != nil && !analyzer.isQuietValue(value, names) {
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

// isQuietValue reports whether an expression runs no code and reads none of the names.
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
		return node.Kind == shimast.KindIdentifier && names[node.Text()]
	})
}
