package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"
)

// sizeGuards are the checks that the emitted code makes while it reads a list, a Set
// or a Map that other code can hold. The proof searches the code of the program only.
// Code that the program does not have can run too, in another program or behind a type
// that does not say the truth: a setter, a getter, a toString. So the proof takes for
// granted that such code adds nothing only where a check stops the loop with an error
// when it does. The check counts the rounds or compares the length; it does not ask
// which code has run, so nothing can hide from it.
//
// The steps of an iterator are such code too: an object of another program behind the
// type of a list can give elements without an end while the loop itself runs nothing. So
// every value is counted that is not proven to be a list of the program's own making.
//
// The method is the one of a termination contract: a size that has to fall is checked
// while the program runs (https://arxiv.org/abs/1808.02101).
type sizeGuards struct {
	// rounds are the for...of statements whose rounds are counted.
	rounds map[*shimast.Node]stepGuard
	// steps are the iterables whose elements are counted while something else than a
	// for...of statement reads them. A pattern stands for the value that it reads.
	steps map[*shimast.Node]stepGuard
	// moved are the patterns that a declaration reads behind itself, by the declaration.
	moved map[*shimast.Node][]*shimast.Node
	// mapped are the functions of flatMap whose results are counted.
	mapped map[*shimast.Node]*shimast.Node
	// comparisons are the values whose keys a method of a Set reads.
	comparisons map[*shimast.Node]bool
	// callbacks are the calls of forEach of a Set or a Map whose callback is counted, with the
	// number of elements that code outside of the program may add meanwhile.
	callbacks map[*shimast.Node]int
	// reads are the limits that a round of a loop reads.
	reads map[*shimast.Node]map[*shimast.Node]limitGuard
	// types are the values that count as a text, a view of bytes or a list because their
	// type says so.
	types map[*shimast.Node]typeGuard
	// places are the calls of indexOf of a list in a loop whose results are compared with their
	// starts.
	places map[*shimast.Node]map[*shimast.Node]bool
	// readers says for each generator whether every reader of it in the program is
	// proven to end. It is true while the answer is searched.
	readers map[*shimast.Node]bool
	// pageLoops are the loops along the nodes of a page.
	pageLoops map[*shimast.Node]pageLoop
}

func newSizeGuards() *sizeGuards {
	return &sizeGuards{
		rounds: map[*shimast.Node]stepGuard{}, steps: map[*shimast.Node]stepGuard{},
		moved: map[*shimast.Node][]*shimast.Node{}, mapped: map[*shimast.Node]*shimast.Node{},
		comparisons: map[*shimast.Node]bool{},
		callbacks:   map[*shimast.Node]int{}, reads: map[*shimast.Node]map[*shimast.Node]limitGuard{},
		types: map[*shimast.Node]typeGuard{}, places: map[*shimast.Node]map[*shimast.Node]bool{},
		readers: map[*shimast.Node]bool{}, pageLoops: map[*shimast.Node]pageLoop{},
	}
}

// typeGuard is what a value has to be, so that its type says the truth.
type typeGuard int

const (
	// noGuard is a value that is asked for nothing.
	noGuard typeGuard = iota
	// isText is a text: its letters stay the same, and its methods are those of the
	// library.
	isText
	// isView is a typed array, whose number of elements has a limit.
	isView
	// isList is a list, a text or a typed array: its length is an integer that no code of the
	// program or of another one can give (https://tc39.es/ecma262/#sec-lengthofarraylike).
	isList
	// isPageList is a collection of a page or a storage: its length is an integer that a list can
	// have too, because the interface declares an unsigned long
	// (https://webidl.spec.whatwg.org/#js-unsigned-long).
	isPageList
)

// limitGuard is how a limit that a loop reads has to stay.
type limitGuard int

const (
	// staysSame is a value that decides something else than the condition of the loop.
	staysSame limitGuard = iota
	// neverRises is a length or a number that the condition compares with a smaller
	// value.
	neverRises
	// neverFalls is a number that the condition compares with a larger value.
	neverFalls
	// risesLittle is a length that the condition compares with a smaller value, while code from
	// outside of the program can add some elements to the list.
	risesLittle
	// fallsAlways is the length of a list from which every round takes an element.
	fallsAlways
	// fallsMostly is the size of a list or a collection from which every round takes an element, while code
	// from outside of the program can add some elements.
	fallsMostly
	// risesAlways is the length of a collection of a page to which every round adds.
	risesAlways
)

// guardGrowth makes sure that code from outside of the program cannot make a traversal
// endless, and is the reason why it can when no check can stand there.
func (search *traversalSearch) guardGrowth(held *shimast.Node) string {
	analyzer := search.analyzer
	if analyzer.holdsOwnCollection(held) || search.countsSteps(held) ||
		search.runsNothing() && search.countsReader() {
		return ""
	}

	name := nodeText(sourceFileOf(held), held)
	if search.runsNothing() {
		return "an object of another program can stand behind the type of " + name + ", and it " + addsElement + name +
			" in every step; the emitted code cannot count the elements here"
	}

	return "code that the program does not show can run between two elements, such as a setter of another program, " +
		"and it " + addsElement + name + "; the emitted code cannot count the elements here"
}

// guardType makes the emitted code check that a value is the text or the typed array
// that its type says, unless the expression itself makes a text. An object of another
// program behind this type has methods of its own: the proof knows nothing of them.
func (analyzer *Analyzer) guardType(value *shimast.Node, guard typeGuard) {
	expression := skipOuter(value)
	if !isPrimitiveLiteral(expression) && expression.Kind != shimast.KindTemplateExpression {
		analyzer.guards.types[value] = guard
	}
}

// guardTypes is guardType for several values.
func (analyzer *Analyzer) guardTypes(values []*shimast.Node, guard typeGuard) {
	for _, value := range values {
		analyzer.guardType(value, guard)
	}
}

// guardFixed makes sure that a text or a typed array that a traversal reads is one, and
// is the reason why that is not known. An object of another program behind one of these
// types has an iterator of its own. A value that can also be a list is not asked, because
// growthOf judges the list and counts its elements.
func (search *traversalSearch) guardFixed(value *shimast.Node) string {
	guard := search.analyzer.fixedKind(value)

	switch {
	case guard == noGuard:
		return ""
	case isArrayPattern(value):
	case guard == isText:
		search.guardText(value)

		return ""
	case !search.runsNothing():
		search.analyzer.guardType(value, isView)
	default:
	}

	// A typed array never gets longer than its buffer may get, so its elements are counted
	// also where something reads on after a pause.
	if search.analyzer.makesCollection(value) || search.countsFixed(value) {
		return ""
	}

	name := nodeText(sourceFileOf(value), value)

	return "an object of another program can stand behind the type of " + name +
		" and give elements without an end; the emitted code cannot count them here"
}

// guardText makes the emitted code check a text that a traversal reads, where neither the
// expression nor the entry of the function makes sure of it.
func (search *traversalSearch) guardText(value *shimast.Node) {
	if !search.runsNothing() || !search.analyzer.isCheckedText(value) {
		search.analyzer.guardType(value, isText)
	}
}

// fixedKind is what a value has to be when its type allows only texts and typed arrays, or
// noGuard when it allows another value.
func (analyzer *Analyzer) fixedKind(value *shimast.Node) typeGuard {
	guard := isText

	for _, kind := range unionMembers(analyzer.checker.GetTypeAtLocation(value)) {
		switch {
		case kind.Flags()&(shimchecker.TypeFlagsStringLike|shimchecker.TypeFlagsNullable) != noFlags:
		case analyzer.collectionOf(kind) == fixedCollection:
			guard = isView
		default:
			return noGuard
		}
	}

	return guard
}

// unionMembers are the types of a union, or the type alone.
func unionMembers(kind *shimchecker.Type) []*shimchecker.Type {
	if kind.Flags()&shimchecker.TypeFlagsUnion != noFlags {
		return kind.Types()
	}

	return []*shimchecker.Type{kind}
}

// isCheckedText reports whether an expression is a text for certain: a written one, or a
// parameter that nothing assigns and whose type the function checks at its entry.
func (analyzer *Analyzer) isCheckedText(expression *shimast.Node) bool {
	expression = skipOuter(expression)
	if isPrimitiveLiteral(expression) || expression.Kind == shimast.KindTemplateExpression {
		return true
	}

	symbol := analyzer.namedVariable(expression)
	if symbol == nil || symbol.ValueDeclaration() == nil || symbol.ValueDeclaration().Kind != shimast.KindParameter {
		return false
	}

	parameter := symbol.ValueDeclaration()

	return analyzer.isCheckedParameter(parameter) && runsBehindEntry(expression, parameter) &&
		!analyzer.isAssignedAnywhere(symbol)
}

// runsBehindEntry reports whether an expression stands behind the checks at the entry of the
// function that has a parameter. The value of another parameter, and an argument of a leading
// super(...), runs in front of them.
func runsBehindEntry(expression, parameter *shimast.Node) bool {
	function := parameter.Parent

	return function.Body() != nil && expression.Pos() >= entryPosition(function) &&
		expression.End() <= function.Body().End()
}

// isCheckedParameter reports whether the check at the entry of a function makes sure that a
// parameter is a text.
func (analyzer *Analyzer) isCheckedParameter(declaration *shimast.Node) bool {
	parameter := declaration.AsParameterDeclaration()
	if parameter.Type == nil || parameter.DotDotDotToken != nil || parameter.QuestionToken != nil ||
		declaration.Name().Kind != shimast.KindIdentifier {
		return false
	}

	checked := analyzer.shapeOf(parameter.Type)

	return analyzer.checker.GetTypeFromTypeNode(parameter.Type).Flags()&shimchecker.TypeFlagsStringLike != noFlags &&
		checked.kind == shapeScalar && checked.contract.DefinitionError == nil
}

// holdsOwnCollection reports whether no code outside of the program can reach an array,
// a Set or a Map: the expression makes it without a method that other code can replace,
// the call makes it for a rest parameter that alone holds it, or a constant of a module
// holds it that no other file and no other value gets.
func (analyzer *Analyzer) holdsOwnCollection(expression *shimast.Node) bool {
	expression = skipOuter(expression)

	switch expression.Kind {
	case shimast.KindArrayLiteralExpression:
		// The pattern of an assignment reads a list, and is none.
		return !isArrayPattern(expression)
	case shimast.KindNewExpression:
		return analyzer.makesCollection(expression)
	case shimast.KindCallExpression:
		return analyzer.makesOwnCollection(expression)
	case shimast.KindArrayBindingPattern:
		return isRestParameter(expression.Parent)
	case shimast.KindIdentifier:
		return analyzer.namesOwnCollection(expression)
	default:
		return false
	}
}

// makesOwnCollection is holdsOwnCollection for a call: it makes the value, and the method
// is one of the library.
func (analyzer *Analyzer) makesOwnCollection(call *shimast.Node) bool {
	callee := skipOuter(call.Expression())
	if accessedName(callee) == nil || !analyzer.makesCollection(call) {
		return false
	}

	object := skipOuter(callee.Expression())

	return object.Kind == shimast.KindIdentifier && analyzer.isGlobalLibrary(object) ||
		isPrimitiveLiteral(object) || analyzer.holdsOwnCollection(object)
}

// namesOwnCollection is holdsOwnCollection for a name.
func (analyzer *Analyzer) namesOwnCollection(name *shimast.Node) bool {
	root := analyzer.rootOf(name)
	if root.symbol == nil || root.isPath {
		return false
	}

	declaration := root.symbol.ValueDeclaration()

	switch root.origin {
	case parameterOrigin:
		return isRestParameter(declaration) && analyzer.holdsAlone(root.symbol)
	case moduleOrigin:
		return !analyzer.isVisibleOutside(declaration) && analyzer.neverGrows(root.symbol)
	default:
		return false
	}
}

// runsNothing reports whether the code between two elements runs no other code.
func (search *traversalSearch) runsNothing() bool {
	return search.runsOnly(search.analyzer.runsNoOtherCode)
}

// runsNothingInStep is runsNothing for the code that one step of a generator runs: the
// reader runs at a yield, when the step is over.
func (search *traversalSearch) runsNothingInStep() bool {
	return search.runsOnly(quietCode{analyzer: search.analyzer, isStep: true}.accepts)
}

// runsOnly reports whether every part of the code between two elements is accepted.
func (search *traversalSearch) runsOnly(accepts func(part *shimast.Node) bool) bool {
	return !search.others && !slices.ContainsFunc(search.code, func(code *shimast.Node) bool {
		return code != nil && slices.ContainsFunc(calledParts(code), func(part *shimast.Node) bool {
			return part != nil && !accepts(part)
		})
	})
}

// calledParts are the parts of a function that a call runs, or the code itself.
func calledParts(code *shimast.Node) []*shimast.Node {
	function := skipOuter(code)
	if !isFunctionExpression(function) {
		return []*shimast.Node{code}
	}

	return slices.Concat(parameterPatterns(function), parameterCode(function), []*shimast.Node{function.Body()})
}

// runsNoOtherCode reports whether code consists of statements, written values and
// variables of the project that it compares by identity, assigns or passes on. It is a
// list of what is known to run nothing: every other kind of syntax, also an addition,
// whose operand can be an object behind a type that is not true, counts as code that
// runs.
func (analyzer *Analyzer) runsNoOtherCode(node *shimast.Node) bool {
	return quietCode{analyzer: analyzer, isStep: false}.accepts(node)
}

// quietCode asks whether code runs no other code.
type quietCode struct {
	analyzer *Analyzer
	// isStep asks it for each step of a generator: the reader runs at a yield, when the
	// step is over. A yield* runs another iterator in the step.
	isStep bool
}

func (quiet quietCode) accepts(node *shimast.Node) bool {
	switch node.Kind {
	case shimast.KindIdentifier:
		return isNameOfDeclaration(node) || quiet.analyzer.namesOwnVariable(node)
	case shimast.KindBinaryExpression, shimast.KindPrefixUnaryExpression, shimast.KindVariableDeclarationList:
		return isQuietForm(node) && quiet.acceptsParts(node)
	case shimast.KindYieldExpression:
		return quiet.acceptsPause(node)
	case shimast.KindBlock, shimast.KindEmptyStatement, shimast.KindExpressionStatement, shimast.KindIfStatement,
		shimast.KindVariableStatement, shimast.KindVariableDeclaration, shimast.KindReturnStatement,
		shimast.KindBreakStatement, shimast.KindContinueStatement, shimast.KindLabeledStatement,
		shimast.KindThrowStatement, shimast.KindConditionalExpression, shimast.KindParenthesizedExpression,
		shimast.KindAsExpression, shimast.KindSatisfiesExpression, shimast.KindNonNullExpression,
		shimast.KindTypeOfExpression, shimast.KindVoidExpression:
		return quiet.acceptsParts(node)
	default:
		return isTypeNode(node) || isFunctionExpression(node) || isWrittenToken(node)
	}
}

// acceptsPause is accepts for a yield.
func (quiet quietCode) acceptsPause(pause *shimast.Node) bool {
	return quiet.isStep && pause.AsYieldExpression().AsteriskToken == nil && quiet.acceptsParts(pause)
}

// acceptsParts is accepts for every part of a node.
func (quiet quietCode) acceptsParts(node *shimast.Node) bool {
	return !node.ForEachChild(func(part *shimast.Node) bool { return !quiet.accepts(part) })
}

// isQuietForm reports whether an operator, or the keyword of a declaration, runs no code.
func isQuietForm(node *shimast.Node) bool {
	switch node.Kind {
	case shimast.KindBinaryExpression:
		return joinsWithoutCode(node.AsBinaryExpression().OperatorToken.Kind)
	case shimast.KindPrefixUnaryExpression:
		return node.AsPrefixUnaryExpression().Operator == shimast.KindExclamationToken
	default:
		return node.Flags&shimast.NodeFlagsUsing == noFlags
	}
}

// joinsWithoutCode reports whether an operator converts none of its operands.
func joinsWithoutCode(operator shimast.Kind) bool {
	switch operator {
	case shimast.KindEqualsToken, shimast.KindEqualsEqualsEqualsToken, shimast.KindExclamationEqualsEqualsToken,
		shimast.KindCommaToken:
		return true
	default:
		return skipsRightSide(operator)
	}
}

// namesOwnVariable reports whether a name is that of a variable of its own file, or
// undefined. Reading an import can run a getter of the module.
func (analyzer *Analyzer) namesOwnVariable(name *shimast.Node) bool {
	symbol := analyzer.checker.GetSymbolAtLocation(name)
	if symbol == nil {
		return false
	}

	declaration := symbol.ValueDeclaration()
	if declaration == nil {
		return name.Text() == undefinedText
	}

	return sourceFileOf(declaration) == sourceFileOf(name)
}

// holdsPause reports whether an expression holds an await or a yield, which cannot
// stand in another function.
func holdsPause(expression *shimast.Node) bool {
	return holdsOutsideFunctions(expression, func(node *shimast.Node) bool {
		return node.Kind == shimast.KindAwaitExpression || node.Kind == shimast.KindYieldExpression
	})
}

// knownReadersEnd reports whether every reader of a generator in the program is known and
// proven to come to its end.
func (analyzer *Analyzer) knownReadersEnd(generator *shimast.Node) bool {
	if known, found := analyzer.guards.readers[generator]; found {
		return known
	}

	analyzer.guards.readers[generator] = true

	ends := analyzer.everyReaderEnds(generator, map[*shimast.Node]bool{})
	if !ends {
		// A loop that is not judged yet can still turn out to end, so this is no final answer.
		delete(analyzer.guards.readers, generator)
	}

	return ends
}
