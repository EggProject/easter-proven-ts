package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// Only an Error or an object of a class that extends it is thrown. The type of a thrown
// value proves nothing: an object with a name and a message has the type Error, and a caught
// value is unknown. What proves it is where the value was made, or a test with instanceof
// (https://tc39.es/ecma262/multipage/abstract-operations.html#sec-ordinaryhasinstance).

const (
	errorName = "Error"
	errorTest = "isError"
	// argumentOf starts the name of an obligation for what code gets that throws it.
	argumentOf = argumentPrefix + "of "
	// whichGets follows the name of this code before the value in a counterexample.
	whichGets      = " gets"
	isAnError      = " is an " + errorName
	assignFunction = "assign"
	rejectFunction = "reject"
	abortFunction  = "abort"
	throwFunction  = "throw"
	// errorCondition describes what a thrown value has to be.
	errorCondition = "Error (an object of Error or of a class that extends it)"
	// nothingThrown stands for a function that does not throw what it gets.
	nothingThrown = ""
	// rejectPosition is the position of reject in the parameters of the function that
	// new Promise gets.
	rejectPosition = 1
)

// obligateError records that a value that is thrown, or that a promise is rejected with, is an
// Error.
func (prover *prover) obligateError(thrown *shimast.Node, given value, what, shows string) {
	isError, known := prover.errorTerm(thrown, given)
	if !known {
		isError = prover.opaqueValue(smt.Boolean, nodeText(prover.file, thrown)+isAnError).term
	}

	prover.record(
		place{
			node: thrown, target: target(what, "", shows, ""), path: "", condition: nil,
			optional: false, written: false,
		},
		smt.And(smt.Not(absentTerm(given)), isError), given, errorCondition,
	)
}

// errorTerm is the condition under which the value of an expression is an Error, and false when
// nothing shows it.
func (prover *prover) errorTerm(node *shimast.Node, given value) (smt.Term, bool) {
	node = skipOuter(node)

	if chosen, found := prover.chosenErrors[node]; found {
		return chosen, true
	}

	switch {
	case prover.analyzer.makesError(node):
		return smt.BooleanLiteral(true), true
	case given.isScalar(), given.array != nil, given.object != nil && given.object.isLiteral,
		node.Kind == shimast.KindNullKeyword, !given.isKnown() && given.mayBeAbsent():
		return smt.BooleanLiteral(false), true
	case node.Kind == shimast.KindIdentifier:
		return prover.errorTermOfName(node)
	default:
		return smt.BooleanLiteral(false), false
	}
}

// errorTermOfName is errorTerm for a name that has one value as long as it exists: whether that
// is an Error is the same at each place that asks.
func (prover *prover) errorTermOfName(name *shimast.Node) (smt.Term, bool) {
	symbol := prover.analyzer.valueSymbol(name)
	if symbol == nil || !prover.hasOneValue(symbol) {
		return smt.BooleanLiteral(false), false
	}

	known, found := prover.errorNames[symbol]
	if !found {
		known = prover.opaqueValue(smt.Boolean, name.Text()+isAnError).term
		prover.errorNames[symbol] = known
	}

	return known, true
}

// hasOneValue reports whether a name is a constant, or a parameter or a caught value of the code
// that is read, which assigns it nowhere.
func (prover *prover) hasOneValue(symbol *shimast.Symbol) bool {
	declaration := symbol.ValueDeclaration()
	if declaration == nil {
		return false
	}

	switch {
	case isConstant(symbol):
		return true
	case declaration.Kind == shimast.KindParameter, declaration.Kind == shimast.KindVariableDeclaration &&
		declaration.Parent.Kind == shimast.KindCatchClause:
		return isInside(declaration, prover.scope) && !prover.assigned[declaration.Name().Text()]
	default:
		return false
	}
}

// chooseError records whether the value that a condition chooses is an Error, when that of one
// of the two values is known.
func (prover *prover) chooseError(node *shimast.Node, condition smt.Term, whenTrue, whenFalse value) {
	expression := node.AsConditionalExpression()
	first, isFirstKnown := prover.errorTerm(expression.WhenTrue, whenTrue)
	second, isSecondKnown := prover.errorTerm(expression.WhenFalse, whenFalse)

	if isFirstKnown && isSecondKnown {
		prover.chosenErrors[node] = smt.IfThenElse(condition, first, second)
	}
}

// keepError gives a constant what is known about the error that it holds.
func (prover *prover) keepError(declaration *shimast.Node, symbol *shimast.Symbol, initial value) {
	initializer := declaration.Initializer()
	if initializer == nil || !isConstantDeclaration(declaration) ||
		skipOuter(initializer).Kind != shimast.KindConditionalExpression {
		return
	}

	if isError, known := prover.errorTerm(initializer, initial); known {
		prover.errorNames[symbol] = isError
	}
}

// learnInstance takes from value instanceof Class, where the class is one of errors, that the
// value is an Error when the test holds.
func (prover *prover) learnInstance(expression *shimast.BinaryExpression, left, holds value) {
	if expression.OperatorToken.Kind == shimast.KindInstanceOfKeyword &&
		prover.analyzer.showsError(expression.Right) {
		prover.learnError(expression.Left, left, holds)
	}
}

// learnError records that a value is an Error when a test holds.
func (prover *prover) learnError(tested *shimast.Node, given, holds value) {
	if !holds.isScalar() || holds.term.Sort != smt.Boolean {
		return
	}

	if isError, known := prover.errorTerm(tested, given); known {
		prover.assume([]smt.Term{implies(holds.term, isError)},
			nodeText(prover.file, tested)+isAnError+" when the test holds")
	}
}

// obligateRejection records that the value is an Error that a call gives to code that throws it:
// Promise.reject, the reject of new Promise, abort of a controller and throw of a generator. It
// also takes what Error.isError and a function that only asks instanceof say of their argument.
func (prover *prover) obligateRejection(node, callee, declaration *shimast.Node, arguments []value, result value) {
	name := nodeText(prover.file, callee)
	rejected := prover.analyzer.rejects(callee, declaration)

	if len(arguments) == settings.EmptyLength {
		if rejected != nothingThrown && rejected != abortFunction {
			prover.obligateError(node, absentValue(), argumentOf+name, name+whichGets)
		}

		return
	}

	first, given := node.Arguments()[settings.FirstElement], arguments[settings.FirstElement]

	switch {
	case rejected != nothingThrown:
		prover.obligateError(first, given, argumentOf+name, name+whichGets)
	case isStandardCall(declaration, "ErrorConstructor", errorTest), prover.analyzer.asksInstance(node, declaration):
		prover.learnError(first, given, result)
	default:
	}
}

func isStandardCall(declaration *shimast.Node, owner, name string) bool {
	return isStandardDeclaration(declaration) &&
		standardFunctionOf(declaration) == standardFunction{owner: owner, name: name}
}

// asksInstance reports whether a call names a function with a type predicate for its first
// parameter whose body only returns whether this is an object of a class of errors.
func (analyzer *Analyzer) asksInstance(call, declaration *shimast.Node) bool {
	predicate := predicateOf(declaration)
	if predicate == nil || declaration.Body() == nil || isAssertion(declaration) ||
		!analyzer.isCalledByName(call, declaration) {
		return false
	}

	first := firstParameter(declaration)
	returned := returnedExpression(declaration.Body())

	if first == nil || returned == nil || returned.Kind != shimast.KindBinaryExpression {
		return false
	}

	test := returned.AsBinaryExpression()

	return test.OperatorToken.Kind == shimast.KindInstanceOfKeyword &&
		namesParameter(skipOuter(test.Left), first) && analyzer.showsError(test.Right)
}

// showsError reports whether every value that instanceof finds to be an object of a class is an
// Error: the class is one of errors, and no function of the project can answer in its place.
func (analyzer *Analyzer) showsError(class *shimast.Node) bool {
	return analyzer.isErrorClass(class) &&
		len(analyzer.testersOf(class, analyzer.instanceTests())) == settings.EmptyLength
}

// rejects is the name of the function that a call gives its first argument to, when that one throws it
// or hands it to code that does, or nothingThrown.
func (analyzer *Analyzer) rejects(callee, declaration *shimast.Node) string {
	if callee.Kind == shimast.KindIdentifier && analyzer.isRejecting(analyzer.valueSymbol(callee)) {
		return rejectFunction
	}

	if !isStandardDeclaration(declaration) {
		return nothingThrown
	}

	function := standardFunctionOf(declaration)

	// The function of PromiseWithResolvers has no name of its own: reject: (reason?: any) => void.
	if function.name == "" && declaration.Parent.Name() != nil {
		function.name = nameOfMember(declaration.Parent)
	}

	switch function.name {
	case rejectFunction, abortFunction, throwFunction:
		return function.name
	default:
		return nothingThrown
	}
}

// isRejecting reports whether a name is the second parameter of the function that new Promise
// gets.
func (analyzer *Analyzer) isRejecting(symbol *shimast.Symbol) bool {
	if symbol == nil || symbol.ValueDeclaration() == nil || symbol.ValueDeclaration().Kind != shimast.KindParameter {
		return false
	}

	parameter := symbol.ValueDeclaration()

	executor := parameter.Parent
	if !isFunctionExpression(executor) || slices.Index(executor.Parameters(), parameter) != rejectPosition {
		return false
	}

	maker := outerParent(executor).parent
	if maker.Kind != shimast.KindNewExpression {
		return false
	}

	class := skipOuter(maker.Expression())

	return analyzer.isLibraryName(class) && class.Text() == "Promise"
}

// obligateRejecting leaves it undecided what a function of new Promise that rejects gets where it is
// handed on: the code that calls it then is not followed.
func (prover *prover) obligateRejecting(name *shimast.Node) {
	if !prover.analyzer.isRejecting(prover.analyzer.valueSymbol(name)) {
		return
	}

	placed := outerParent(name)
	if placed.parent.Kind == shimast.KindCallExpression && placed.parent.Expression() == placed.child {
		return
	}

	prover.obligateError(name, unknownValue(), argumentOf+name.Text()+" where it is handed on", name.Text()+whichGets)
}

// makesError reports whether an expression always gives an Error: a new object of a class of errors,
// a constant that holds one, Object.assign of one, and the call of a function that returns only
// such values.
func (analyzer *Analyzer) makesError(node *shimast.Node) bool {
	node = skipOuter(node)

	known, found := analyzer.errorMakers[node]
	if !found {
		// A function that returns what it returns itself makes nothing.
		analyzer.errorMakers[node] = false
		known = analyzer.searchErrorMaker(node)
		analyzer.errorMakers[node] = known
	}

	return known
}

func (analyzer *Analyzer) searchErrorMaker(node *shimast.Node) bool {
	switch node.Kind {
	case shimast.KindNewExpression:
		return analyzer.isErrorClass(node.Expression())
	case shimast.KindConditionalExpression:
		chosen := node.AsConditionalExpression()

		return analyzer.makesError(chosen.WhenTrue) && analyzer.makesError(chosen.WhenFalse)
	case shimast.KindIdentifier:
		return analyzer.holdsMadeError(analyzer.valueSymbol(node))
	case shimast.KindCallExpression:
		return analyzer.callMakesError(node)
	default:
		return false
	}
}

// holdsMadeError reports whether a name is a constant that an error was made for.
func (analyzer *Analyzer) holdsMadeError(symbol *shimast.Symbol) bool {
	if symbol == nil || !isConstant(symbol) || isPattern(symbol.ValueDeclaration().Name()) {
		return false
	}

	initializer := symbol.ValueDeclaration().Initializer()

	return initializer != nil && analyzer.makesError(initializer)
}

func (analyzer *Analyzer) callMakesError(call *shimast.Node) bool {
	declaration := analyzer.resolvedDeclaration(call)

	switch {
	case call.AsCallExpression().QuestionDotToken != nil || declaration == nil:
		return false
	case analyzer.isLibraryErrorClass(skipOuter(call.Expression())):
		// Error("text") is new Error("text").
		return true
	case isStandardCall(declaration, "ObjectConstructor", assignFunction):
		return !hasSpreadBefore(call.Arguments(), settings.FirstElement) &&
			analyzer.makesError(call.Arguments()[settings.FirstElement])
	default:
		return analyzer.isCalledByName(call, declaration) && analyzer.returnsMadeErrors(declaration)
	}
}

// returnsMadeErrors reports whether every return of a function gives an error that is made there.
// A function whose type allows undefined can also end without one.
func (analyzer *Analyzer) returnsMadeErrors(function *shimast.Node) bool {
	if function.Body() == nil || function.Type() == nil || isGenerator(function) ||
		analyzer.canEndWithout(analyzer.checker.GetTypeAtLocation(function.Type())) ||
		function.ModifierFlags()&shimast.ModifierFlagsAsync != noFlags {
		return false
	}

	returned := returnedExpressions(function)

	return len(returned) > settings.EmptyLength && all(returned, analyzer.makesError)
}

// canEndWithout reports whether TypeScript lets a function with a result type end without a return.
func (analyzer *Analyzer) canEndWithout(result *shimchecker.Type) bool {
	return result.Flags()&shimchecker.TypeFlagsAnyOrUnknown != noFlags || analyzer.mayBeUndefined(result)
}

// isErrorClass reports whether an expression names a class whose objects are errors: Error and the
// classes of the standard library that extend it, and a class of the project whose chain of
// extends ends at one of them. A class that only a declaration describes proves nothing. A
// constructor that returns an object of its own, a decorator and another prototype can each give
// any other object.
func (analyzer *Analyzer) isErrorClass(class *shimast.Node) bool {
	line, isKnown := analyzer.knownLine(class)
	if !isKnown || slices.ContainsFunc(line, func(own *shimast.Node) bool {
		return isAmbient(own) || returnsValue(own) || analyzer.isRebased(own)
	}) {
		return false
	}

	if len(line) > settings.EmptyLength {
		class = extendedBy(line[len(line)-singleArgument])
	}

	return class != nil && analyzer.isLibraryErrorClass(analyzer.standsFor(class))
}

// isLibraryErrorClass reports whether a name is Error or a class of the standard library whose
// interface extends it.
func (analyzer *Analyzer) isLibraryErrorClass(class *shimast.Node) bool {
	symbol := analyzer.namedValue(class)
	if symbol == nil || symbol.ValueDeclaration() == nil || !isStandardDeclaration(symbol.ValueDeclaration()) {
		return false
	}

	return analyzer.isErrorInterface(symbol)
}

func (analyzer *Analyzer) isErrorInterface(symbol *shimast.Symbol) bool {
	return slices.ContainsFunc(symbol.Declarations(), func(declaration *shimast.Node) bool {
		if declaration.Kind != shimast.KindInterfaceDeclaration || !isStandardDeclaration(declaration) {
			return false
		}

		return symbol.Name() == errorName && isGlobalScope(declaration.Parent) ||
			slices.ContainsFunc(heritageOf(declaration), func(extended *shimast.Node) bool {
				base := analyzer.namedValue(extendedName(extended))

				return base != nil && analyzer.isErrorInterface(base)
			})
	})
}

// extendedName is the name in an extends clause: that of an interface holds a type, and that of a
// class an expression.
func extendedName(extended *shimast.Node) *shimast.Node {
	if extended.Kind == shimast.KindTypeReference {
		return extended.AsTypeReferenceNode().TypeName
	}

	return extended.Expression()
}

// namedValue is the symbol of a name, or of the member that an access such as WebAssembly.RuntimeError
// names, or nil.
func (analyzer *Analyzer) namedValue(node *shimast.Node) *shimast.Symbol {
	switch node.Kind {
	case shimast.KindIdentifier:
		return analyzer.valueSymbol(node)
	case shimast.KindPropertyAccessExpression:
		return analyzer.valueSymbol(node.Name())
	default:
		return nil
	}
}
