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

// assignedNames returns the names of every identifier assigned in node
// (=, compound assignments, ++ and --), outside nested functions.
func assignedNames(node *shimast.Node) map[string]bool {
	names := map[string]bool{}

	var visit func(current *shimast.Node, nested bool)

	visit = func(current *shimast.Node, nested bool) {
		if target := assignmentTarget(current); target != nil && !nested {
			names[target.Text()] = true
		}

		current.ForEachChild(func(child *shimast.Node) bool {
			visit(child, nested || shimast.IsFunctionLike(child))

			return false
		})
	}
	visit(node, false)

	return names
}

// assignmentTarget returns the identifier a node assigns, or nil.
func assignmentTarget(node *shimast.Node) *shimast.Node {
	target := assignedExpression(node)
	if target == nil {
		return nil
	}

	target = skipOuter(target)
	if target.Kind != shimast.KindIdentifier {
		return nil
	}

	return target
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
func scanScope(scope *shimast.Node, inlined func(function *shimast.Node) bool) scopeNames {
	names := scopeNames{
		volatile: map[string]bool{}, unstable: map[string]bool{}, escaping: map[string]bool{}, inlined: inlined,
	}
	if scope != nil {
		names.scanOwn(scope)
	}

	for _, name := range exportedNames(scope) {
		names.unstable[name] = true
		names.escaping[name] = true
	}

	return names
}

// scanOwn scans code of the scope itself, outside nested functions and class
// static blocks.
func (names scopeNames) scanOwn(node *shimast.Node) {
	names.recordArrayUse(node)
	node.ForEachChild(func(child *shimast.Node) bool {
		if shimast.IsFunctionLike(child) && !names.inlined(child) ||
			child.Kind == shimast.KindClassStaticBlockDeclaration {
			names.scanNested(child)
		} else {
			names.scanOwn(child)
		}

		return false
	})
}

// scanNested scans code in a nested function or class static block: the
// bindings it assigns are volatile.
func (names scopeNames) scanNested(node *shimast.Node) {
	if target := assignmentTarget(node); target != nil {
		names.volatile[target.Text()] = true
	}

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
		return isReadOf(parent, identifier) && assignmentTarget(parent.Parent) == nil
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
// parameter (or includes with one argument). Calling any other method could
// change the object.
func isArrayPropertyRead(access *shimast.Node) bool {
	call := access.Parent
	if call == nil || call.Kind != shimast.KindCallExpression || call.Expression() != access {
		return true
	}

	name := access.AsPropertyAccessExpression().Name().Text()
	if name == toSortedMethod || name == reduceMethod || name == reduceRightMethod {
		return true
	}

	if !isArrayOperationName(name) || len(call.Arguments()) != singleArgument {
		return false
	}

	return name == includesMethod || isCallback(skipOuter(call.Arguments()[settings.FirstElement]))
}

// isWriteTarget reports whether node is the target of an assignment,
// ++, -- or delete.
func isWriteTarget(node *shimast.Node) bool {
	parent := node.Parent
	for parent != nil && parent.Kind == shimast.KindParenthesizedExpression {
		node, parent = parent, parent.Parent
	}

	if parent == nil {
		return false
	}

	switch parent.Kind {
	case shimast.KindBinaryExpression:
		return isAssignmentOperator(parent.AsBinaryExpression().OperatorToken.Kind) &&
			parent.AsBinaryExpression().Left == node
	case shimast.KindPrefixUnaryExpression, shimast.KindPostfixUnaryExpression, shimast.KindDeleteExpression:
		return true
	default:
		return false
	}
}
