package analyze

import (
	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"
)

// This file follows the paths of a pathSearch through an expression, in the order in which the
// language evaluates its parts (https://tc39.es/ecma262/#sec-evaluation-order).

// evaluation says how the evaluation of an expression can end on a path that has not passed
// what the search looks for.
type evaluation struct {
	falls  bool
	throws bool
}

// follow joins the evaluation of the part behind: it decides alone whether the path goes on.
func (found *evaluation) follow(next evaluation) {
	found.falls = next.falls
	found.throws = found.throws || next.throws
}

// always reports whether every evaluation of an expression that ends normally
// passes what the search looks for.
func (search *pathSearch) always(node *shimast.Node) bool { return !search.evaluate(node).falls }

// evaluate follows an expression, or nothing. A function that is written there does not run.
func (search *pathSearch) evaluate(node *shimast.Node) evaluation {
	if node == nil || isTypeNode(node) {
		return evaluation{falls: true, throws: false}
	}

	if shimast.IsFunctionLike(node) {
		return search.evaluateKey(node)
	}

	found := search.evaluateParts(node)
	if !found.falls {
		return found
	}

	search.reached(node)

	switch {
	case !mayBeLeftOut(node) && search.passes(node):
		return evaluation{falls: false, throws: found.throws}
	case search.leavesCaller(node):
		return evaluation{falls: false, throws: true}
	default:
		return evaluation{falls: true, throws: found.throws || search.canThrow(node)}
	}
}

// evaluateKey follows the calculated name of a method.
func (search *pathSearch) evaluateKey(function *shimast.Node) evaluation {
	if name := function.Name(); name != nil && name.Kind == shimast.KindComputedPropertyName {
		return search.evaluate(name)
	}

	return evaluation{falls: true, throws: false}
}

// evaluateParts follows the parts of an expression.
func (search *pathSearch) evaluateParts(node *shimast.Node) evaluation {
	switch {
	case isClass(node):
		// Its fields and its static blocks run at other times or not at all.
		search.evaluateChildren(node)

		return evaluation{falls: true, throws: true}
	case mayBeLeftOut(node):
		return search.evaluateChain(node)
	default:
	}

	switch node.Kind {
	case shimast.KindConditionalExpression:
		return search.evaluateChoice(node.AsConditionalExpression())
	case shimast.KindBinaryExpression:
		return search.evaluateOperation(node)
	case shimast.KindVariableDeclaration:
		return search.inOrder(node.Initializer(), node.Name())
	case shimast.KindBindingElement:
		return search.withDefault(node.Initializer(), node.PropertyName(), node.Name())
	case shimast.KindShorthandPropertyAssignment:
		return search.withDefault(node.AsShorthandPropertyAssignment().ObjectAssignmentInitializer, node.Name())
	default:
		return search.evaluateChildren(node)
	}
}

func (search *pathSearch) evaluateChildren(node *shimast.Node) evaluation {
	found := evaluation{falls: true, throws: false}

	node.ForEachChild(func(part *shimast.Node) bool {
		found.follow(search.evaluate(part))

		return !found.falls
	})

	return found
}

// inOrder follows expressions that run one after the other.
func (search *pathSearch) inOrder(parts ...*shimast.Node) evaluation {
	found := evaluation{falls: true, throws: false}

	for _, part := range parts {
		if found.falls {
			found.follow(search.evaluate(part))
		}
	}

	return found
}

// withDefault follows parts of a pattern that run, and a default value that runs only for
// undefined.
func (search *pathSearch) withDefault(value *shimast.Node, parts ...*shimast.Node) evaluation {
	found := search.inOrder(parts...)
	if found.falls {
		found.throws = search.evaluate(value).throws || found.throws
	}

	return found
}

func (search *pathSearch) evaluateChoice(choice *shimast.ConditionalExpression) evaluation {
	found := search.evaluate(choice.Condition)
	if !found.falls {
		return found
	}

	whenTrue, whenFalse := search.evaluate(choice.WhenTrue), search.evaluate(choice.WhenFalse)

	return evaluation{
		falls: whenTrue.falls || whenFalse.falls, throws: found.throws || whenTrue.throws || whenFalse.throws,
	}
}

// evaluateOperation follows both sides of an operator. The value of an assignment is there
// before a pattern takes it apart.
func (search *pathSearch) evaluateOperation(node *shimast.Node) evaluation {
	operation := node.AsBinaryExpression()

	switch {
	case skipsRightSide(operation.OperatorToken.Kind) || isDefaultValue(operation.Right):
		return search.withDefault(operation.Right, operation.Left)
	case isPlainAssignment(node) && isPatternLiteral(operation.Left):
		return search.inOrder(operation.Right, operation.Left)
	default:
		return search.inOrder(operation.Left, operation.Right)
	}
}

// isPatternLiteral reports whether the target of an assignment is a pattern.
func isPatternLiteral(target *shimast.Node) bool {
	kind := skipOuter(target).Kind

	return kind == shimast.KindArrayLiteralExpression || kind == shimast.KindObjectLiteralExpression
}

// mayBeLeftOut reports whether a node is a part of an optional chain behind its first
// expression, so that it does not run for undefined or null.
func mayBeLeftOut(node *shimast.Node) bool {
	return node.Flags&shimast.NodeFlagsOptionalChain != noFlags
}

// evaluateChain follows a part of an optional chain: only what stands in front of it runs for
// certain.
func (search *pathSearch) evaluateChain(node *shimast.Node) evaluation {
	found := search.evaluate(node.Expression())
	if !found.falls {
		return found
	}

	node.ForEachChild(func(part *shimast.Node) bool {
		if part != node.Expression() {
			found.throws = search.evaluate(part).throws || found.throws
		}

		return false
	})

	return found
}

// skipsRightSide reports whether an operator may leave its right side out.
func skipsRightSide(operator shimast.Kind) bool {
	switch operator {
	case shimast.KindAmpersandAmpersandToken, shimast.KindBarBarToken, shimast.KindQuestionQuestionToken,
		shimast.KindAmpersandAmpersandEqualsToken, shimast.KindBarBarEqualsToken,
		shimast.KindQuestionQuestionEqualsToken:
		return true
	default:
		return false
	}
}

// canThrow reports whether a node can throw by itself, when none of its parts did. Only
// written values, variables, comparisons, assignments of variables and what holds them cannot.
func (search *pathSearch) canThrow(node *shimast.Node) bool {
	switch node.Kind {
	case shimast.KindIdentifier:
		return search.analyzer.canBeTooEarly(node)
	case shimast.KindBinaryExpression:
		return !isCalmOperator(node.AsBinaryExpression().OperatorToken.Kind)
	case shimast.KindVariableDeclarationList:
		// The method that using calls at the end of the block can throw.
		return node.Flags&shimast.NodeFlagsUsing != noFlags
	case shimast.KindNumericLiteral, shimast.KindStringLiteral, shimast.KindNoSubstitutionTemplateLiteral,
		shimast.KindTrueKeyword, shimast.KindFalseKeyword, shimast.KindNullKeyword,
		shimast.KindExpressionStatement, shimast.KindVariableStatement, shimast.KindVariableDeclaration,
		shimast.KindParenthesizedExpression, shimast.KindAsExpression, shimast.KindSatisfiesExpression,
		shimast.KindNonNullExpression, shimast.KindConditionalExpression, shimast.KindEmptyStatement:
		return false
	default:
		return true
	}
}

// canBeTooEarly reports whether code can name a variable before its declaration has run, which
// throws: only a parameter, a function and a variable of the same function are there for
// certain, because TypeScript reports the others that stand in front of their declaration
// (https://tc39.es/ecma262/#sec-let-and-const-declarations).
func (analyzer *Analyzer) canBeTooEarly(name *shimast.Node) bool {
	symbol := analyzer.valueSymbol(name)
	if symbol == nil || symbol.ValueDeclaration() == nil {
		return name.Text() != undefinedName
	}

	declaration := symbol.ValueDeclaration()

	return declaration.Kind != shimast.KindParameter && declaration.Kind != shimast.KindFunctionDeclaration &&
		(outerFunction(declaration) == nil || outerFunction(declaration) != outerFunction(name))
}

// isCalmOperator reports whether an operator runs no code of its operands: a
// strict comparison, a logical operator, a comma or a plain assignment.
func isCalmOperator(operator shimast.Kind) bool {
	switch operator {
	case shimast.KindEqualsEqualsEqualsToken, shimast.KindExclamationEqualsEqualsToken, shimast.KindEqualsToken,
		shimast.KindCommaToken:
		return true
	default:
		return skipsRightSide(operator)
	}
}

// leavingState is what is known about the end of a function.
type leavingState int

const (
	// isAsked is a function whose code is being followed.
	isAsked leavingState = iota
	alwaysThrows
	canEnd
)

// leavesCaller reports whether a call never gives a value: it runs a function of the project
// that has the type never, and every path through its code ends in an error. The type alone
// proves nothing, because an assertion can give it to every value.
func (search *pathSearch) leavesCaller(call *shimast.Node) bool {
	if call.Kind != shimast.KindCallExpression || mayBeLeftOut(call) {
		return false
	}

	returned := search.analyzer.checker.GetTypeAtLocation(call)
	if returned == nil || returned.Flags()&shimchecker.TypeFlagsNever == noFlags {
		return false
	}

	function := search.analyzer.calledFunction(call, skipOuter(call.Expression()))
	if function == nil || function.Body() == nil || !isPlainFunction(function) {
		return false
	}

	if _, isKnown := search.leaves[function]; !isKnown {
		search.followFunction(function)
	}

	return search.leaves[function] != canEnd
}

// followFunction finds out whether every path through the code of a function ends in an error.
func (search *pathSearch) followFunction(function *shimast.Node) {
	search.leaves[function] = isAsked

	inner := search.analyzer.newPathSearch(func(*shimast.Node) bool { return false })
	inner.leaves = search.leaves

	left := newExits()
	if body := function.Body(); body.Kind == shimast.KindBlock {
		left = inner.in(body)
	} else {
		left.falls = inner.evaluate(body).falls
	}

	if !left.falls && !left.returns {
		search.leaves[function] = alwaysThrows

		return
	}

	// What was found out before can rest on the opposite.
	for known, state := range search.leaves {
		if state == alwaysThrows {
			delete(search.leaves, known)
		}
	}

	search.leaves[function] = canEnd
}
