package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// The type arguments of a call can stand away from it: const keepItem = keep<Item> writes them
// where the function is named, and keepItem(item) has none
// (https://www.typescriptlang.org/docs/handbook/release-notes/typescript-4-7.html#instantiation-expressions).

// instantiationOf is the node that writes the type arguments of a call or a new: the call itself,
// or the instantiation expression that it calls, also through the names that hold it. It is the
// call when nothing writes them.
func (analyzer *Analyzer) instantiationOf(call *shimast.Node) *shimast.Node {
	if len(call.TypeArguments()) > settings.EmptyLength {
		return call
	}

	met := map[*shimast.Node]bool{}

	for callee := calleeOf(call); callee != nil && !met[callee]; callee = analyzer.valueBehind(callee) {
		if callee.Kind == shimast.KindExpressionWithTypeArguments {
			return callee
		}

		met[callee] = true
	}

	return call
}

// valueBehind is the expression that a name, a field or an element was given, or nil.
func (analyzer *Analyzer) valueBehind(expression *shimast.Node) *shimast.Node {
	name := expression

	switch expression.Kind {
	case shimast.KindElementAccessExpression:
		return sameInstantiation(analyzer.valueBehind(skipOuter(expression.Expression())))
	case shimast.KindPropertyAccessExpression:
		name = expression.Name()
	default:
	}

	if name.Kind != shimast.KindIdentifier {
		return nil
	}

	symbol := analyzer.valueSymbol(name)
	if symbol == nil {
		return nil
	}

	return heldValue(symbol.ValueDeclaration())
}

// sameInstantiation is the first element of a list whose elements all write the same type
// arguments, or nil: which element a call takes does not matter then.
func sameInstantiation(list *shimast.Node) *shimast.Node {
	if list == nil || list.Kind != shimast.KindArrayLiteralExpression || len(list.Elements()) == settings.EmptyLength {
		return nil
	}

	first := list.Elements()[settings.FirstElement]
	text := nodeText(sourceFileOf(list), first)

	if slices.ContainsFunc(list.Elements(), func(element *shimast.Node) bool {
		return element.Kind != shimast.KindExpressionWithTypeArguments || nodeText(sourceFileOf(list), element) != text
	}) {
		return nil
	}

	return first
}

// heldValue is the expression that gives a variable or a field without an annotation its type,
// or nil.
func heldValue(declaration *shimast.Node) *shimast.Node {
	if declaration == nil {
		return nil
	}

	switch declaration.Kind {
	case shimast.KindVariableDeclaration, shimast.KindPropertyDeclaration, shimast.KindPropertyAssignment:
		if declaration.Type() == nil && declaration.Initializer() != nil {
			return skipOuter(declaration.Initializer())
		}
	default:
	}

	return nil
}

// writesTypeArguments reports whether the type arguments of a call are written somewhere.
func (analyzer *Analyzer) writesTypeArguments(call *shimast.Node) bool {
	return len(analyzer.instantiationOf(call).TypeArguments()) > settings.EmptyLength
}

// hidesTypeArguments reports whether a call goes to a generic function whose type arguments were
// written somewhere the plugin does not follow, as in tools[0](item) for [keep<Item>, keep<Row>]. The type of
// what is called has no type parameters then, and TypeScript has dropped the conditions. Where no
// type arguments of the function have a condition, nothing is dropped.
func (analyzer *Analyzer) hidesTypeArguments(call *shimast.Node) bool {
	signature := analyzer.checker.GetResolvedSignature(call)
	if signature == nil || signature.Declaration() == nil || analyzer.writesTypeArguments(call) {
		return false
	}

	kind := shimchecker.SignatureKindCall
	if call.Kind == shimast.KindNewExpression {
		kind = shimchecker.SignatureKindConstruct
	}

	if kind == shimchecker.SignatureKindConstruct && analyzer.classNamed(calleeOf(call)) != nil {
		// The class or what it extends writes them.
		return false
	}

	return slices.ContainsFunc(typeParts(analyzer.checker.GetTypeAtLocation(calleeOf(call))),
		func(called *shimchecker.Type) bool {
			return slices.ContainsFunc(shimchecker.Checker_getSignaturesOfType(analyzer.checker, called, kind),
				func(signature *shimchecker.Signature) bool {
					return isInstantiated(signature) && analyzer.functionsWithConditions()[signature.Declaration()]
				})
		})
}

// isInstantiated reports whether a signature has lost the type parameters of its declaration.
func isInstantiated(signature *shimchecker.Signature) bool {
	return signature.Declaration() != nil && len(signature.TypeParameters()) == settings.EmptyLength &&
		len(signature.Declaration().TypeParameters()) > settings.EmptyLength
}

// functionsWithConditions are the declarations of the generic functions that get type arguments
// away from a call, keep<Good> or typeof keep<Good>, one of which can have a condition.
func (analyzer *Analyzer) functionsWithConditions() map[*shimast.Node]bool {
	if analyzer.conditioned == nil {
		analyzer.conditioned = map[*shimast.Node]bool{}

		for _, file := range analyzer.program.TSProgram.SourceFiles() {
			if !isStandardLibraryFile(file) {
				visitAll(file.AsNode(), analyzer.addWithConditions)
			}
		}
	}

	return analyzer.conditioned
}

func (analyzer *Analyzer) addWithConditions(node *shimast.Node) {
	if node.Kind != shimast.KindExpressionWithTypeArguments && node.Kind != shimast.KindTypeQuery ||
		!slices.ContainsFunc(node.TypeArguments(), func(argument *shimast.Node) bool {
			return analyzer.isOpen(argument) || analyzer.containsContract(argument)
		}) {
		return
	}

	named := analyzer.checker.GetTypeAtLocation(node)
	for _, signature := range slices.Concat(
		shimchecker.Checker_getSignaturesOfType(analyzer.checker, named, shimchecker.SignatureKindCall),
		shimchecker.Checker_getSignaturesOfType(analyzer.checker, named, shimchecker.SignatureKindConstruct),
	) {
		if signature.Declaration() != nil {
			analyzer.conditioned[signature.Declaration()] = true
		}
	}
}
