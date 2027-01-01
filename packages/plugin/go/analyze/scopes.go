package analyze

import (
	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

func isStatement(node *shimast.Node) bool {
	return node.Kind >= shimast.KindFirstStatement && node.Kind <= shimast.KindLastStatement ||
		node.Kind == shimast.KindBlock
}

// isTypeNode reports whether a node is a type. TypeScript also puts the types that a
// comment of a JavaScript file states into its tree, as in @param {?string} name.
func isTypeNode(node *shimast.Node) bool {
	return node.Kind >= shimast.KindFirstTypeNode && node.Kind <= shimast.KindLastTypeNode ||
		node.Kind >= shimast.KindFirstJSDocNode && node.Kind <= shimast.KindLastJSDocNode
}

func isAssignmentOperator(kind shimast.Kind) bool {
	return kind >= shimast.KindFirstAssignment && kind <= shimast.KindLastAssignment
}

// isLogicalAssignment reports whether an operator is &&=, ||= or ??=: it
// stores the value on its right as it is, and only when the value on its left
// decides so.
func isLogicalAssignment(kind shimast.Kind) bool {
	return kind == shimast.KindAmpersandAmpersandEqualsToken || kind == shimast.KindBarBarEqualsToken ||
		kind == shimast.KindQuestionQuestionEqualsToken
}

// givesRight reports whether a binary expression is the value on its right.
func givesRight(operator shimast.Kind) bool {
	return operator == shimast.KindCommaToken || operator == shimast.KindEqualsToken
}

// givesEither reports whether a binary expression is the value on its left or
// the one on its right.
func givesEither(operator shimast.Kind) bool {
	return operator == shimast.KindAmpersandAmpersandToken || operator == shimast.KindBarBarToken ||
		operator == shimast.KindQuestionQuestionToken || isLogicalAssignment(operator)
}

// assignedNames returns the names of every identifier assigned in node (see
// assignedExpression), outside nested functions, and none for nil. The callback of
// an inlined forEach is no nested function: it runs as code of the scope.
func (analyzer *Analyzer) assignedNames(node *shimast.Node) map[string]bool {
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
			visit(child, nested || shimast.IsFunctionLike(child) && !analyzer.isInlinedForEachCallback(child))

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
	// escaping are the names a nested function mentions other than a read, and
	// those another file can name: it can alias or change the value whenever
	// it is called.
	escaping map[string]bool
	// nested are the names a nested function mentions.
	nested map[string][]*shimast.Node
	// inlined reports whether a function is analysed as code of the scope
	// (the callback of an inlined forEach).
	inlined func(function *shimast.Node) bool
	// keepsParts reports whether nested code only reads from the object a name
	// stands for.
	keepsParts func(identifier *shimast.Node) bool
}

// scanScope finds, by name, the bindings that nested functions assign
// (volatile) and the bindings mentioned anywhere other than a read: for...of,
// values[index], a field read, values.length, or a modelled array method
// (map, filter, flatMap, every, some, find, includes) with one callback of at
// most one parameter. An array or object literal stored in such a binding
// could be changed or aliased, so its known contents are not kept. Matching
// by name only makes both sets larger, never smaller.
func (analyzer *Analyzer) scanScope(scope []*shimast.Node) scopeNames {
	names := scopeNames{
		volatile: map[string]bool{}, unstable: map[string]bool{}, escaping: map[string]bool{},
		nested:  map[string][]*shimast.Node{},
		inlined: analyzer.isInlinedForEachCallback, keepsParts: analyzer.keepsParts,
	}

	for _, node := range scope {
		switch {
		case node == nil:
		case isFieldValue(node):
			// The scope is the initial value itself.
			names.scanOwn(node)
		default:
			names.scan(node)
		}

		for _, name := range exportedNames(node) {
			names.unstable[name] = true
			names.escaping[name] = true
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

			// A place left out, as in [, second], has no name.
			if name := node.Name(); name != nil {
				name.ForEachChild(visit)
			}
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
// function, a class static block or the initial value of a field.
func (names scopeNames) scan(node *shimast.Node) {
	if shimast.IsFunctionLike(node) && !names.inlined(node) ||
		node.Kind == shimast.KindClassStaticBlockDeclaration || isFieldValue(node) {
		names.scanNested(node)
	} else {
		names.scanOwn(node)
	}
}

// isFieldValue reports whether a node is the initial value of a field, which has a proof of
// its own: it runs where an object is made, or with the class for a static field.
func isFieldValue(node *shimast.Node) bool {
	return node.Parent != nil && node.Parent.Kind == shimast.KindPropertyDeclaration &&
		node.Parent.Initializer() == node
}

// scanNested scans code in a nested function or class static block: the
// bindings it assigns are volatile.
func (names scopeNames) scanNested(node *shimast.Node) {
	addAssignedNames(names.volatile, node)
	names.recordArrayUse(node)

	if node.Kind == shimast.KindIdentifier {
		names.nested[node.Text()] = append(names.nested[node.Text()], node)
	}

	if node.Kind == shimast.KindIdentifier &&
		(!isArrayRead(node) || !isDeclarationName(node) && !names.keepsParts(node)) {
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
	return access.Expression() == identifier && !isWritten(access)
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
