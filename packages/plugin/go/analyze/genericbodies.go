package analyze

import (
	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// A function whose result has the type of its type parameter can give back only what it got of that type,
// because nothing else has the type: https://dl.acm.org/doi/10.1145/99370.99404. TypeScript lets a body
// leave this rule with an assertion, with a value of the type any and with ++ on a parameter.

// givesOnlyArguments reports whether a generic function follows that rule. What stands behind a signature
// without a body is compared with it where it is stored (resultGap).
func (analyzer *Analyzer) givesOnlyArguments(declaration *shimast.Node) bool {
	if isStandardDeclaration(declaration) || analyzer.isComparedSignature(declaration) {
		return true
	}

	if known, found := analyzer.givingArguments[declaration]; found {
		return known
	}

	// A function that calls itself follows the rule when the rest of its body does.
	started := len(analyzer.assumedGiving)
	analyzer.assumedGiving = append(analyzer.assumedGiving, declaration)
	analyzer.givingArguments[declaration] = true

	body := analyzer.bodyBehind(declaration)
	gives := body != nil && !analyzer.leavesItsTypes(body)

	if !gives {
		analyzer.dropAssumed(started)
	}

	if started == settings.FirstElement {
		analyzer.assumedGiving = nil
	}

	return gives
}

// dropAssumed remembers that the function whose walk started there breaks the rule. The answers for the
// functions behind it can rest on the assumption that it does not, so they go.
func (analyzer *Analyzer) dropAssumed(started int) {
	for _, assumed := range analyzer.assumedGiving[started:] {
		delete(analyzer.givingArguments, assumed)
	}

	analyzer.givingArguments[analyzer.assumedGiving[started]] = false
	analyzer.assumedGiving = analyzer.assumedGiving[:started]
}

// isComparedSignature reports whether a declaration of the project is a part of a type, so that each
// function behind it was compared with it.
func (analyzer *Analyzer) isComparedSignature(declaration *shimast.Node) bool {
	switch declaration.Kind {
	case shimast.KindMethodSignature, shimast.KindFunctionType, shimast.KindCallSignature:
		return analyzer.projectFiles.has(sourceFileOf(declaration))
	default:
		return false
	}
}

// bodyBehind is the function with the body that a call of a declaration runs, or nil.
func (analyzer *Analyzer) bodyBehind(declaration *shimast.Node) *shimast.Node {
	if analyzer.visibleBody(declaration) {
		return declaration
	}

	if declaration.Symbol() == nil {
		return nil
	}

	for _, other := range declaration.Symbol().Declarations() {
		if shimast.IsFunctionLike(other) && analyzer.visibleBody(other) &&
			ownTypeParameter(analyzer, other, other.Type()) != nil {
			return other
		}
	}

	return nil
}

// leavesItsTypes reports whether code can give a value a type that it does not have.
func (analyzer *Analyzer) leavesItsTypes(node *shimast.Node) bool {
	return shimast.IsExpressionNode(node) && analyzer.changesItsType(node) ||
		node.ForEachChild(analyzer.leavesItsTypes)
}

func (analyzer *Analyzer) changesItsType(expression *shimast.Node) bool {
	shown := analyzer.checker.GetTypeAtLocation(expression)
	if shown.Flags()&shimchecker.TypeFlagsAny != noFlags {
		return true
	}

	switch expression.Kind {
	case shimast.KindAsExpression, shimast.KindTypeAssertionExpression:
		asserted := assertedType(expression)

		return asserted != nil && (analyzer.isOpen(asserted) || shown.Flags()&shimchecker.TypeFlagsNever != noFlags)
	case shimast.KindNonNullExpression:
		return shown.Flags()&shimchecker.TypeFlagsNever != noFlags
	case shimast.KindPrefixUnaryExpression, shimast.KindPostfixUnaryExpression:
		changed := unaryOperand(expression)

		return changed != nil &&
			analyzer.checker.GetTypeAtLocation(changed).Flags()&shimchecker.TypeFlagsTypeParameter != noFlags
	case shimast.KindCallExpression:
		return analyzer.calledLeavesTypes(expression)
	default:
		return false
	}
}

// calledLeavesTypes reports whether a function that the body calls with its type parameter can leave the
// rule, or says with a type predicate that a value has the type.
func (analyzer *Analyzer) calledLeavesTypes(call *shimast.Node) bool {
	signature := analyzer.checker.GetResolvedSignature(call)
	if signature == nil || signature.Declaration() == nil {
		return true
	}

	declaration := signature.Declaration()
	if declaration.Type() == nil || !analyzer.isOpen(declaration.Type()) {
		return false
	}

	return declaration.Type().Kind == shimast.KindTypePredicate || !analyzer.givesOnlyArguments(declaration)
}
