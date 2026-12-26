package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// isInside reports whether a node stands in another one, or is it.
func isInside(node, outer *shimast.Node) bool {
	for ; node != nil; node = node.Parent {
		if node == outer {
			return true
		}
	}

	return false
}

// typeMayBeCallable reports whether a value of a type can be a function.
func (analyzer *Analyzer) typeMayBeCallable(current *shimchecker.Type) bool {
	switch {
	case current == nil:
		return true
	case current.Flags()&shimchecker.TypeFlagsUnionOrIntersection != noFlags:
		return slices.ContainsFunc(current.Types(), analyzer.typeMayBeCallable)
	case current.Flags()&primitiveFlags != noFlags:
		return false
	case current.Flags()&shimchecker.TypeFlagsObject != noFlags:
		return len(shimchecker.Checker_getSignaturesOfType(
			analyzer.checker, current, shimchecker.SignatureKindCall,
		)) > settings.EmptyLength
	default:
		return true
	}
}

// isNewValue reports whether a constant holds a list, a Set, a Map or an object
// that its declaration makes.
func (analyzer *Analyzer) isNewValue(symbol *shimast.Symbol) bool {
	declaration := symbol.ValueDeclaration()

	return declaration != nil && declaration.Kind == shimast.KindVariableDeclaration &&
		isConstantDeclaration(declaration) && declaration.Initializer() != nil &&
		analyzer.makesValue(declaration.Initializer())
}

// makesValue reports whether an expression gives a new value that nothing else
// holds.
func (analyzer *Analyzer) makesValue(expression *shimast.Node) bool {
	if outerAssertion(expression) != nil {
		return false
	}

	switch expression = skipOuter(expression); expression.Kind {
	case shimast.KindArrayLiteralExpression, shimast.KindObjectLiteralExpression:
		return true
	case shimast.KindNewExpression:
		return analyzer.makesPlainObject(expression)
	case shimast.KindCallExpression:
		return analyzer.makesList(expression)
	default:
		return false
	}
}

// makesList reports whether a call of the standard library returns a list that
// nothing else holds.
func (analyzer *Analyzer) makesList(call *shimast.Node) bool {
	name := accessedName(skipOuter(call.Expression()))

	return name != nil && analyzer.callsStandardLibrary(call) && slices.Contains([]string{
		mapMethod,
		filterMethod,
		flatMapMethod,
		flatMethod,
		sliceMethod,
		concatMethod,
		toSortedMethod,
		"toReversed",
		"toSpliced",
		"with",
		fromMethod,
		"of",
		keysMethod,
		valuesMethod,
		entriesMethod,
		splitMethod,
		"match",
		spliceMethod,
		"getOwnPropertyNames",
	}, name.Text()) && analyzer.isArrayLike(analyzer.checker.GetTypeAtLocation(call))
}

// isAssignedIn reports whether code writes a variable, apart from its
// declaration.
func (analyzer *Analyzer) isAssignedIn(symbol *shimast.Symbol, code *shimast.Node) bool {
	return slices.ContainsFunc(analyzer.usesOf(symbol), func(use *shimast.Node) bool {
		return isWriteTarget(use) && isInside(use, code)
	})
}

// usesOf are the places of the file of a variable that name it, in order,
// without its declaration. The names of a file are collected once.
func (analyzer *Analyzer) usesOf(symbol *shimast.Symbol) []*shimast.Node {
	declaration := symbol.ValueDeclaration()
	if declaration == nil {
		return nil
	}

	file := sourceFileOf(declaration)
	if analyzer.uses[file] == nil {
		analyzer.uses[file] = analyzer.collectUses(file)
	}

	return analyzer.uses[file][symbol]
}

func (analyzer *Analyzer) collectUses(file *shimast.SourceFile) map[*shimast.Symbol][]*shimast.Node {
	uses := map[*shimast.Symbol][]*shimast.Node{}

	var visit func(node *shimast.Node) bool

	visit = func(node *shimast.Node) bool {
		if node.Kind == shimast.KindIdentifier && !isNameOfDeclaration(node) {
			symbol := analyzer.checker.GetSymbolAtLocation(node)
			if node.Parent.Kind == shimast.KindShorthandPropertyAssignment {
				symbol = analyzer.checker.GetShorthandAssignmentValueSymbol(node.Parent)
			}

			if symbol != nil {
				uses[symbol] = append(uses[symbol], node)
			}
		}

		node.ForEachChild(visit)

		return false
	}
	file.AsNode().ForEachChild(visit)

	return uses
}

// isNameOfDeclaration reports whether an identifier is the name of a variable
// where it is declared for the first time.
func isNameOfDeclaration(identifier *shimast.Node) bool {
	switch parent := identifier.Parent; parent.Kind {
	case shimast.KindVariableDeclaration, shimast.KindParameter, shimast.KindBindingElement:
		return parent.Name() == identifier && !isRedeclaration(parent)
	default:
		return false
	}
}

// isOnlyHolder reports whether a constant holds a new value and no other
// variable, field, element or function holds it while a loop runs: every use reads
// it, calls a method of the library on it, returns it, or runs behind the loop.
func (analyzer *Analyzer) isOnlyHolder(symbol *shimast.Symbol, loop *shimast.Node) bool {
	declaration := symbol.ValueDeclaration()

	return analyzer.isNewValue(symbol) && !isExportedVariable(declaration) &&
		!slices.ContainsFunc(analyzer.usesOf(symbol), func(use *shimast.Node) bool {
			return !analyzer.keepsHolder(use, declaration) && !runsBehind(use, declaration, loop)
		})
}

// runsBehind reports whether a use of a variable runs only behind the last round
// of a loop, for the value that its declaration made.
func runsBehind(use, declaration, loop *shimast.Node) bool {
	home := functionAround(declaration)
	if functionAround(use) != home || functionAround(loop) != home {
		return false
	}

	last := loop

	for node := loop.Parent; node != nil && !isInside(declaration, node); node = node.Parent {
		if _, repeats := loopKinds()[node.Kind]; repeats {
			last = node
		}
	}

	return use.Pos() >= last.End()
}

// keepsHolder reports whether a use of a variable gives its value to nothing
// else.
func (analyzer *Analyzer) keepsHolder(use, declaration *shimast.Node) bool {
	if !analyzer.runsWith(use, declaration) {
		return false
	}

	use = withOuter(use)

	switch parent := use.Parent; parent.Kind {
	case shimast.KindReturnStatement, shimast.KindSpreadElement:
		return true
	case shimast.KindForOfStatement:
		return parent.Expression() == use
	case shimast.KindElementAccessExpression:
		return parent.Expression() == use && callOf(parent) == nil
	case shimast.KindPropertyAccessExpression:
		call := callOf(parent)

		return call == nil || call.Kind == shimast.KindCallExpression && analyzer.callsStandardLibrary(call) &&
			!analyzer.givesReceiver(call, parent.Name().Text())
	default:
		return false
	}
}

// givesReceiver reports whether a method of a list returns the list, or gives it
// to a callback, where something can take it.
func (analyzer *Analyzer) givesReceiver(call *shimast.Node, method string) bool {
	returnsIt := slices.Contains([]string{
		sortMethod, reverseMethod, fillMethod, copyWithinMethod, addMethod, "set", valueOfMember,
	}, method) && withOuter(call).Parent.Kind != shimast.KindExpressionStatement

	return returnsIt || slices.ContainsFunc(call.Arguments(), func(argument *shimast.Node) bool {
		callback := skipOuter(argument)
		if !isFunctionExpression(callback) {
			return analyzer.typeMayBeCallable(analyzer.checker.GetTypeAtLocation(argument))
		}

		// A callback gets the list behind the element and the index, and one of
		// reduce behind the result, the element and the index.
		limit := elementAndIndex
		if method == reduceMethod || method == reduceRightMethod {
			limit++
		}

		return len(callback.Parameters()) > limit || getsAllArguments(callback)
	})
}

// elementAndIndex is the number of parameters of a callback that does not get
// the list.
const elementAndIndex = 2

// runsWith reports whether a use of a variable runs only while the function that
// declares it does: it stands in this function, or in callbacks written in calls
// of the methods of a list, which call them at once.
func (analyzer *Analyzer) runsWith(use, declaration *shimast.Node) bool {
	home := functionAround(declaration)

	for function := functionAround(use); function != home; function = functionAround(function) {
		if function == nil || !isFunctionExpression(function) || !isPlainFunction(function) {
			return false
		}

		call := withOuter(function).Parent
		if call.Kind != shimast.KindCallExpression || !analyzer.callsStandardLibrary(call) {
			return false
		}

		callee := skipOuter(call.Expression())
		if accessedName(callee) == nil ||
			!analyzer.isArrayLike(analyzer.checker.GetTypeAtLocation(callee.Expression())) {
			return false
		}
	}

	return true
}

// functionAround is the function a node stands in, or nil for the code outside
// every function.
func functionAround(node *shimast.Node) *shimast.Node {
	for node = node.Parent; node != nil; node = node.Parent {
		if shimast.IsFunctionLike(node) || node.Kind == shimast.KindClassStaticBlockDeclaration {
			return node
		}
	}

	return nil
}

// isOlderThan reports whether the list that a parameter holds was made before the
// new value of a constant: the function has got the list before its code runs, and
// the constant is declared in this code or in a function that the loop calls.
func (found *growth) isOlderThan(parameter, constant *shimast.Symbol) bool {
	declaration := parameter.ValueDeclaration()
	if declaration == nil || declaration.Kind != shimast.KindParameter || !found.analyzer.isNewValue(constant) {
		return false
	}

	function := declaration.Parent
	if found.analyzer.isAssignedIn(parameter, function) {
		return false
	}

	if isInside(constant.ValueDeclaration(), function) {
		return true
	}

	called := functionAround(constant.ValueDeclaration())

	return called != nil && found.isSearched(called) && !isInside(function, called)
}
