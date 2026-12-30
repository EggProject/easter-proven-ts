package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// A type guard can say of an object that it is a number: instanceof is false
// for an object that has the structure of the class, and a function that is
// declared with a type predicate can return any answer. typeof and a comparison
// with null, undefined or a literal are never wrong.

// collectNarrowed records that instanceof or a type predicate narrows a value.
func (analyzer *Analyzer) collectNarrowed(value *shimast.Node) {
	value = skipOuter(value)

	switch value.Kind {
	case shimast.KindIdentifier:
		analyzer.effects.members.narrowed[analyzer.valueSymbol(value)] = true
	case shimast.KindPropertyAccessExpression:
		analyzer.effects.members.narrowed[analyzer.valueSymbol(value.Name())] = true
	case shimast.KindElementAccessExpression:
		analyzer.effects.members.elementNarrowed = true
	default:
	}
}

// collectGuard records what a call of a function of the project with a type
// predicate narrows.
func (analyzer *Analyzer) collectGuard(call *shimast.Node) {
	declaration := analyzer.projectCallee(call)
	if declaration == nil || predicateOf(declaration) == nil {
		return
	}

	proven := analyzer.provesPredicate(declaration)

	if callee := calleeOf(call); isMemberAccess(callee) {
		analyzer.collectNarrowed(callee.Expression())
		analyzer.collectMisled(callee.Expression(), proven)
	}

	for _, argument := range call.Arguments() {
		analyzer.collectNarrowed(argument)
		analyzer.collectMisled(argument, proven)
	}
}

// prototypeMember is the member of a class whose type is the type of its objects.
const prototypeMember = "prototype"

// nameMember is the name of a function or of an error.
const nameMember = "name"

// hasOnlyOwnObjects reports whether every object of the type of a class was made
// by the class or a subclass, so that instanceof never says no of one: it has a
// private or protected member, which no other object can have.
func (analyzer *Analyzer) hasOnlyOwnObjects(class *shimast.Node) bool {
	made := analyzer.checker.GetPropertyOfType(analyzer.checker.GetTypeAtLocation(class), prototypeMember)
	if made == nil {
		return false
	}

	prototype := shimchecker.Checker_getTypeOfSymbol(analyzer.checker, made)

	return slices.ContainsFunc(shimchecker.Checker_getPropertiesOfType(analyzer.checker, prototype),
		func(member *shimast.Symbol) bool {
			return member.ValueDeclaration() != nil && isHiddenMember(member.ValueDeclaration())
		})
}

// collectMisled records a name that instanceof or a type predicate gives another
// type without a proof.
func (analyzer *Analyzer) collectMisled(node *shimast.Node, proven bool) {
	node = skipOuter(node)

	switch {
	case proven:
	case node.Kind == shimast.KindIdentifier:
		analyzer.effects.members.misled[analyzer.valueSymbol(node)] = true
	case node.Kind == shimast.KindPropertyAccessExpression:
		analyzer.effects.members.misled[analyzer.valueSymbol(node.Name())] = true
	default:
	}
}

// provesPredicate reports whether the body of a type predicate for a number, a
// text or another value that is no object shows that it is right: it returns
// typeof value === "string".
func (analyzer *Analyzer) provesPredicate(function *shimast.Node) bool {
	predicate := predicateOf(function)
	if predicate == nil || predicate.AsTypePredicateNode().Type == nil || function.Body() == nil {
		return false
	}

	tested := testedTypeOf(returnedExpression(function.Body()))
	if tested == nil || tested.value.Kind != shimast.KindIdentifier || tested.name.Kind != shimast.KindStringLiteral {
		return false
	}

	name := predicate.AsTypePredicateNode().ParameterName
	if name.Kind != shimast.KindIdentifier {
		// A predicate about this says nothing about what the body tests.
		return false
	}

	promised := analyzer.checker.GetTypeAtLocation(predicate.AsTypePredicateNode().Type)

	return tested.value.Text() == name.Text() &&
		analyzer.checker.TypeToString(promised) == tested.name.Text()
}

// typeTest are the value and the text of typeof value === text.
type typeTest struct {
	value *shimast.Node
	name  *shimast.Node
}

// testedTypeOf reads a comparison as a typeTest, or gives nil.
func testedTypeOf(test *shimast.Node) *typeTest {
	if test == nil || test.Kind != shimast.KindBinaryExpression ||
		test.AsBinaryExpression().OperatorToken.Kind != shimast.KindEqualsEqualsEqualsToken {
		return nil
	}

	tested := skipOuter(test.AsBinaryExpression().Left)
	if tested.Kind != shimast.KindTypeOfExpression {
		return nil
	}

	return &typeTest{value: skipOuter(tested.Expression()), name: skipOuter(test.AsBinaryExpression().Right)}
}

// returnedExpression is what a body that only returns gives, or nil.
func returnedExpression(body *shimast.Node) *shimast.Node {
	if body.Kind != shimast.KindBlock {
		return skipOuter(body)
	}

	statements := body.AsBlock().Statements.Nodes
	if len(statements) != singleArgument || statements[settings.FirstElement].Kind != shimast.KindReturnStatement ||
		statements[settings.FirstElement].AsReturnStatement().Expression == nil {
		return nil
	}

	return skipOuter(statements[settings.FirstElement].AsReturnStatement().Expression)
}

// isMisled reports whether an expression names a value that instanceof or a
// type predicate can have given its type without a proof.
func (analyzer *Analyzer) isMisled(node *shimast.Node) bool {
	node = skipOuter(node)

	switch node.Kind {
	case shimast.KindIdentifier:
		return analyzer.memberIndex().misled[analyzer.valueSymbol(node)]
	case shimast.KindPropertyAccessExpression:
		return analyzer.memberIndex().misled[analyzer.valueSymbol(node.Name())]
	default:
		return false
	}
}

// predicateOf is the type predicate a function is declared with, or nil.
func predicateOf(declaration *shimast.Node) *shimast.Node {
	if !shimast.IsFunctionLike(declaration) || declaration.Type() == nil ||
		declaration.Type().Kind != shimast.KindTypePredicate {
		return nil
	}

	return declaration.Type()
}

// hidesObject reports whether the value of an expression can be an object
// although its type says that it is none, because of such a guard.
func (analyzer *Analyzer) hidesObject(node *shimast.Node) bool {
	node = skipOuter(node)

	var symbol *shimast.Symbol

	switch node.Kind {
	case shimast.KindIdentifier:
		symbol = analyzer.valueSymbol(node)
	case shimast.KindPropertyAccessExpression:
		symbol = analyzer.valueSymbol(node.Name())
	case shimast.KindElementAccessExpression:
		return analyzer.memberIndex().elementNarrowed && !analyzer.isReference(node) &&
			analyzer.holdsReferences(node.Expression())
	default:
		return false
	}

	return symbol != nil && analyzer.memberIndex().narrowed[symbol] && !analyzer.isReference(node) &&
		analyzer.isReferenceType(shimchecker.Checker_getTypeOfSymbol(analyzer.checker, symbol))
}

// hidesByGuard reports whether an argument is a function whose type predicate
// says of an element that it is no object: filter(isNumber).
func (analyzer *Analyzer) hidesByGuard(argument *shimast.Node) bool {
	function := analyzer.functionValue(argument)
	if function == nil || predicateOf(function) == nil {
		return false
	}

	narrowed := predicateOf(function).AsTypePredicateNode().Type

	return narrowed != nil && !analyzer.isReferenceType(analyzer.checker.GetTypeAtLocation(narrowed))
}
