package analyze

import (
	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

func isStatement(node *shimast.Node) bool {
	return node.Kind >= shimast.KindFirstStatement && node.Kind <= shimast.KindLastStatement ||
		node.Kind == shimast.KindBlock
}

func isTypeNode(node *shimast.Node) bool {
	return node.Kind >= shimast.KindFirstTypeNode && node.Kind <= shimast.KindLastTypeNode
}

func isAssignmentOperator(kind shimast.Kind) bool {
	return kind >= shimast.KindFirstAssignment && kind <= shimast.KindLastAssignment
}

// assignedNames returns the names of every identifier assigned in node (see
// assignedExpression), outside nested functions, and none for nil.
func assignedNames(node *shimast.Node) map[string]bool {
	names := map[string]bool{}
	if node == nil {
		return names
	}

	var visit func(current *shimast.Node, nested bool)

	visit = func(current *shimast.Node, nested bool) {
		if !nested {
			addAssignedNames(names, current)
		}

		current.ForEachChild(func(child *shimast.Node) bool {
			visit(child, nested || shimast.IsFunctionLike(child))

			return false
		})
	}
	visit(node, false)

	return names
}

// addAssignedNames adds the names of the variables a node assigns, also through
// a pattern such as [first] = values, and through a second declaration.
func addAssignedNames(names map[string]bool, node *shimast.Node) {
	if isRedeclaration(node) {
		names[node.Name().Text()] = true
	}

	assigned := assignedExpression(node)
	if assigned == nil {
		return
	}

	forEachTarget(assigned, func(target *shimast.Node) {
		if target.Kind == shimast.KindIdentifier {
			names[target.Text()] = true
		}
	})
}

// isRedeclaration reports whether a declaration names a variable that another
// declaration of the function names too: var last = -1 writes the variable that
// var last = 1 or a parameter has made.
func isRedeclaration(node *shimast.Node) bool {
	switch node.Kind {
	case shimast.KindVariableDeclaration, shimast.KindBindingElement:
	default:
		return false
	}

	name := node.Name()

	return name != nil && name.Kind == shimast.KindIdentifier && node.Symbol() != nil &&
		len(node.Symbol().Declarations()) > singleDeclaration
}

// forEachTarget visits every variable, field and element that an assignment to
// assigned writes: assigned itself, or the targets inside a pattern.
func forEachTarget(assigned *shimast.Node, visit func(target *shimast.Node)) {
	assigned = skipOuter(assigned)

	switch assigned.Kind {
	case shimast.KindShorthandPropertyAssignment:
		visit(assigned.Name())
	case shimast.KindPropertyAssignment:
		forEachTarget(assigned.Initializer(), visit)
	case shimast.KindBinaryExpression:
		forEachTarget(assigned.AsBinaryExpression().Left, visit)
	case shimast.KindSpreadElement, shimast.KindSpreadAssignment:
		forEachTarget(assigned.Expression(), visit)
	case shimast.KindArrayLiteralExpression, shimast.KindObjectLiteralExpression:
		assigned.ForEachChild(func(child *shimast.Node) bool {
			forEachTarget(child, visit)

			return false
		})
	case shimast.KindOmittedExpression:
	default:
		visit(assigned)
	}
}

// assignedExpression returns the expression a node assigns (=, compound
// assignments, ++, -- and the binding of for...in and for...of), or nil.
func assignedExpression(node *shimast.Node) *shimast.Node {
	switch node.Kind {
	case shimast.KindBinaryExpression:
		if isAssignmentOperator(node.AsBinaryExpression().OperatorToken.Kind) {
			return node.AsBinaryExpression().Left
		}
	case shimast.KindPrefixUnaryExpression:
		if operator := node.AsPrefixUnaryExpression().Operator; operator == shimast.KindPlusPlusToken ||
			operator == shimast.KindMinusMinusToken {
			return node.AsPrefixUnaryExpression().Operand
		}
	case shimast.KindPostfixUnaryExpression:
		return node.AsPostfixUnaryExpression().Operand
	case shimast.KindForInStatement, shimast.KindForOfStatement:
		return node.AsForInOrOfStatement().Initializer
	default:
	}

	return nil
}

// scopeNames are the names scanScope finds in a scope.
type scopeNames struct {
	// volatile are the bindings that nested functions assign.
	volatile map[string]bool
	// unstable are the names mentioned anywhere other than a read.
	unstable map[string]bool
	// escaping are the names a nested function mentions other than a read: it
	// can alias or change the value whenever it is called.
	escaping map[string]bool
	// inlined reports whether a function is analysed as code of the scope
	// (the callback of an inlined forEach).
	inlined func(function *shimast.Node) bool
}

// scanScope finds, by name, the bindings that nested functions assign
// (volatile) and the bindings mentioned anywhere other than a read: for...of,
// values[index], a field read, values.length, or a modelled array method
// (map, filter, flatMap, every, some, find, includes) with one callback of at
// most one parameter. An array or object literal stored in such a binding
// could be changed or aliased, so its known contents are not kept. Matching
// by name only makes both sets larger, never smaller.
func scanScope(scope []*shimast.Node, inlined func(function *shimast.Node) bool) scopeNames {
	names := scopeNames{
		volatile: map[string]bool{}, unstable: map[string]bool{}, escaping: map[string]bool{}, inlined: inlined,
	}

	for _, node := range scope {
		if node != nil {
			names.scan(node)
		}
	}

	return names
}

// parameterCode is the code in the parameters of a function: their defaults,
// also those in a pattern, and the computed names of a pattern. A function in it
// can change a parameter while the body runs.
func parameterCode(function *shimast.Node) []*shimast.Node {
	var (
		code  []*shimast.Node
		visit func(node *shimast.Node) bool
	)

	visit = func(node *shimast.Node) bool {
		switch node.Kind {
		case shimast.KindBindingElement:
			code = append(code, node.PropertyName(), node.Initializer())
			node.Name().ForEachChild(visit)
		case shimast.KindParameter:
			code = append(code, node.Initializer())
			node.Name().ForEachChild(visit)
		default:
		}

		return false
	}

	for _, parameter := range function.Parameters() {
		visit(parameter)
	}

	return code
}

// scanOwn scans code of the scope itself, outside nested functions and class
// static blocks.
func (names scopeNames) scanOwn(node *shimast.Node) {
	names.recordArrayUse(node)
	node.ForEachChild(func(child *shimast.Node) bool {
		names.scan(child)

		return false
	})
}

// scan scans a node as code of the scope, or as nested code when it is a
// function or a class static block.
func (names scopeNames) scan(node *shimast.Node) {
	if shimast.IsFunctionLike(node) && !names.inlined(node) || node.Kind == shimast.KindClassStaticBlockDeclaration {
		names.scanNested(node)
	} else {
		names.scanOwn(node)
	}
}

// scanNested scans code in a nested function or class static block: the
// bindings it assigns are volatile.
func (names scopeNames) scanNested(node *shimast.Node) {
	addAssignedNames(names.volatile, node)
	names.recordArrayUse(node)

	if node.Kind == shimast.KindIdentifier && !isArrayRead(node) {
		names.escaping[node.Text()] = true
	}

	node.ForEachChild(func(child *shimast.Node) bool {
		names.scanNested(child)

		return false
	})
}

// recordArrayUse records an identifier mentioned anywhere other than an
// array read.
func (names scopeNames) recordArrayUse(node *shimast.Node) {
	if node.Kind == shimast.KindIdentifier && !isArrayRead(node) {
		names.unstable[node.Text()] = true
	}
}

func isArrayRead(identifier *shimast.Node) bool {
	parent := identifier.Parent
	if parent == nil {
		return false
	}

	switch parent.Kind {
	case shimast.KindVariableDeclaration:
		return parent.Name() == identifier
	case shimast.KindForOfStatement:
		return parent.AsForInOrOfStatement().Expression == identifier
	case shimast.KindElementAccessExpression:
		// A method called through an element access can change its object.
		return isReadOf(parent, identifier) && callOf(parent) == nil
	case shimast.KindPropertyAccessExpression:
		return isReadOf(parent, identifier) && isArrayPropertyRead(parent)
	default:
		return false
	}
}

// isReadOf reports whether access reads a property or an element of
// identifier without writing it.
func isReadOf(access, identifier *shimast.Node) bool {
	return access.Expression() == identifier && !isWriteTarget(access)
}

// isArrayPropertyRead reports whether a property access reads a field or the
// length, or calls a modelled array method with one callback of at most one
// parameter (or includes with one argument), toSorted, or reduce with a callback
// that does not get the array. Calling any other method could change the object.
func isArrayPropertyRead(access *shimast.Node) bool {
	call := callOf(access)
	if call == nil {
		return true
	}

	if call.Kind != shimast.KindCallExpression {
		return false
	}

	switch access.AsPropertyAccessExpression().Name().Text() {
	case toSortedMethod:
		return true
	case reduceMethod, reduceRightMethod:
		return isFoldWithoutArray(call)
	default:
		return isArrayOperationRead(access, call)
	}
}

// isArrayOperationRead reports whether a call of a method calls a modelled array
// method that gets nothing to change the array with.
func isArrayOperationRead(access, call *shimast.Node) bool {
	name := access.AsPropertyAccessExpression().Name().Text()

	if !isArrayOperationName(name) || len(call.Arguments()) != singleArgument {
		return false
	}

	return name == includesMethod || isCallback(skipOuter(call.Arguments()[settings.FirstElement]))
}

// callOf returns the call or the tagged template that calls node as a function,
// or nil. Parentheses and assertions around the function keep its object.
func callOf(node *shimast.Node) *shimast.Node {
	node = withOuter(node)

	parent := node.Parent
	if parent == nil {
		return nil
	}

	if parent.Kind == shimast.KindCallExpression && parent.Expression() == node ||
		parent.Kind == shimast.KindTaggedTemplateExpression && parent.AsTaggedTemplateExpression().Tag == node {
		return parent
	}

	return nil
}

// withOuter returns the outermost of the parentheses and assertions around a
// node, or the node itself: skipOuter leads back to the node.
func withOuter(node *shimast.Node) *shimast.Node {
	for node.Parent != nil && skipOuter(node.Parent) != node.Parent {
		node = node.Parent
	}

	return node
}

// isWriteTarget reports whether node is written by an assignment, ++, --, a
// for...in, a for...of or delete, also as a part of a pattern.
func isWriteTarget(node *shimast.Node) bool {
	node = withOuter(node)

	parent := node.Parent
	if parent == nil {
		return false
	}

	return parent.Kind == shimast.KindDeleteExpression || assignedExpression(parent) == node ||
		isPatternPart(parent, node) && isWriteTarget(parent)
}

// isPatternPart reports whether node is a target inside parent when parent is
// a pattern or a part of one.
func isPatternPart(parent, node *shimast.Node) bool {
	switch parent.Kind {
	case shimast.KindArrayLiteralExpression, shimast.KindObjectLiteralExpression, shimast.KindSpreadElement,
		shimast.KindSpreadAssignment:
		return true
	case shimast.KindPropertyAssignment:
		return parent.Initializer() == node
	default:
		return false
	}
}
