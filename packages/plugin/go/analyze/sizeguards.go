package analyze

import (
	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// sizeGuards are the checks that the emitted code makes while it reads a list, a Set
// or a Map that other code can hold. The proof searches the code of the program only.
// Code that the program does not have can run too, in another program or behind a type
// that does not say the truth: a setter, a getter, a toString. So the proof takes for
// granted that such code adds nothing only where a check stops the loop with an error
// when it does. The check counts the rounds or compares the length; it does not ask
// which code has run, so nothing can hide from it.
//
// The method is the one of a termination contract: a size that has to fall is checked
// while the program runs (https://arxiv.org/abs/1808.02101).
type sizeGuards struct {
	// rounds are the for...of statements whose rounds are counted, with the expression
	// of the value whose size limits them.
	rounds map[*shimast.Node]*shimast.Node
	// steps are the iterables that a function of the library reads, with the expression
	// of the value whose size limits the steps.
	steps map[*shimast.Node]*shimast.Node
	// callbacks are the calls of forEach of a Set or a Map whose callback is counted.
	callbacks map[*shimast.Node]bool
	// reads are the limits that a round of a loop reads.
	reads map[*shimast.Node]map[*shimast.Node]limitGuard
	// types are the values that count as a text or a view of bytes because their type
	// says so.
	types map[*shimast.Node]typeGuard
	// readers says for each generator whether every reader of it in the program is
	// proven to end. It is true while the answer is searched.
	readers map[*shimast.Node]bool
}

func newSizeGuards() *sizeGuards {
	return &sizeGuards{
		rounds: map[*shimast.Node]*shimast.Node{}, steps: map[*shimast.Node]*shimast.Node{},
		callbacks: map[*shimast.Node]bool{}, reads: map[*shimast.Node]map[*shimast.Node]limitGuard{},
		types: map[*shimast.Node]typeGuard{}, readers: map[*shimast.Node]bool{},
	}
}

// typeGuard is what a value has to be, so that its type says the truth.
type typeGuard int

const (
	// isText is a text: its letters stay the same, and its methods are those of the
	// library.
	isText typeGuard = iota + 1
	// isView is a typed array, whose number of elements has a limit.
	isView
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
)

// guardGrowth makes sure that code from outside of the program cannot make a traversal
// endless, and is the reason why it can when no check can stand there.
func (search *traversalSearch) guardGrowth(held *shimast.Node, isAlone bool) string {
	analyzer := search.analyzer
	if isAlone || analyzer.holdsOwnCollection(held) || search.runsNothing() || search.countsSteps(held) {
		return ""
	}

	name := nodeText(sourceFileOf(held), held)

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

// guardFixed makes sure that a text or a typed array that a traversal reads is one,
// where code runs that could add elements to another value. A value that can also be a
// list is not asked, because growthOf judges the list and counts its rounds.
func (search *traversalSearch) guardFixed(value *shimast.Node) {
	if search.runsNothing() {
		return
	}

	guard := isText

	kinds := []*shimchecker.Type{search.analyzer.checker.GetTypeAtLocation(value)}
	if kinds[settings.FirstElement].Flags()&shimchecker.TypeFlagsUnion != noFlags {
		kinds = kinds[settings.FirstElement].Types()
	}

	for _, kind := range kinds {
		switch {
		case kind.Flags()&(shimchecker.TypeFlagsStringLike|shimchecker.TypeFlagsNullable) != noFlags:
		case search.analyzer.collectionOf(kind) == fixedCollection:
			guard = isView
		default:
			return
		}
	}

	search.analyzer.guardType(value, guard)
}

// holdsOwnCollection reports whether no code outside of the program can reach an array,
// a Set or a Map: the expression makes it without a method that other code can replace,
// or a constant of a module holds it that no other file and no other value gets.
func (analyzer *Analyzer) holdsOwnCollection(expression *shimast.Node) bool {
	expression = skipOuter(expression)

	switch expression.Kind {
	case shimast.KindArrayLiteralExpression:
		return true
	case shimast.KindNewExpression:
		return analyzer.makesCollection(expression)
	case shimast.KindCallExpression:
		callee := skipOuter(expression.Expression())
		if accessedName(callee) == nil || !analyzer.makesCollection(expression) {
			return false
		}

		object := skipOuter(callee.Expression())

		return object.Kind == shimast.KindIdentifier && analyzer.isGlobalLibrary(object) ||
			isPrimitiveLiteral(object) || analyzer.holdsOwnCollection(object)
	case shimast.KindIdentifier:
		root := analyzer.rootOf(expression)

		return root.origin == moduleOrigin && !root.isPath && !isVisibleOutside(root.symbol.ValueDeclaration()) &&
			analyzer.neverGrows(root.symbol)
	default:
		return false
	}
}

// runsNothing reports whether the code between two elements runs no other code.
func (search *traversalSearch) runsNothing() bool {
	if search.others {
		return false
	}

	for _, code := range search.code {
		if code == nil {
			continue
		}

		if function := skipOuter(code); isFunctionExpression(function) {
			for _, part := range append(parameterCode(function), function.Body()) {
				if part != nil && !search.analyzer.runsNoOtherCode(part) {
					return false
				}
			}
		} else if !search.analyzer.runsNoOtherCode(code) {
			return false
		}
	}

	return true
}

// runsNoOtherCode reports whether code consists of statements, written values and
// variables of the project that it compares by identity, assigns or passes on. It is a
// list of what is known to run nothing: every other kind of syntax, also an addition,
// whose operand can be an object behind a type that is not true, counts as code that
// runs.
func (analyzer *Analyzer) runsNoOtherCode(node *shimast.Node) bool {
	if isTypeNode(node) {
		return true
	}

	switch node.Kind {
	case shimast.KindFunctionExpression, shimast.KindArrowFunction:
		return true
	case shimast.KindIdentifier:
		return isNameOfDeclaration(node) || analyzer.namesOwnVariable(node)
	case shimast.KindBinaryExpression:
		if !joinsWithoutCode(node.AsBinaryExpression().OperatorToken.Kind) {
			return false
		}
	case shimast.KindPrefixUnaryExpression:
		if node.AsPrefixUnaryExpression().Operator != shimast.KindExclamationToken {
			return false
		}
	case shimast.KindVariableDeclarationList:
		if node.Flags&shimast.NodeFlagsUsing != noFlags {
			return false
		}
	case shimast.KindBlock, shimast.KindEmptyStatement, shimast.KindExpressionStatement, shimast.KindIfStatement,
		shimast.KindVariableStatement, shimast.KindVariableDeclaration, shimast.KindReturnStatement,
		shimast.KindBreakStatement, shimast.KindContinueStatement, shimast.KindLabeledStatement,
		shimast.KindThrowStatement, shimast.KindConditionalExpression, shimast.KindParenthesizedExpression,
		shimast.KindAsExpression, shimast.KindSatisfiesExpression, shimast.KindNonNullExpression,
		shimast.KindTypeOfExpression, shimast.KindVoidExpression, shimast.KindConstKeyword,
		shimast.KindExclamationToken, shimast.KindQuestionToken, shimast.KindColonToken:
	default:
		return isPrimitiveLiteral(node) || node.Kind >= shimast.KindFirstToken && node.Kind <= shimast.KindLastToken
	}

	runsNothing := true

	node.ForEachChild(func(part *shimast.Node) bool {
		runsNothing = analyzer.runsNoOtherCode(part)

		return !runsNothing
	})

	return runsNothing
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

// countsSteps notes the check that counts the elements of a value while they are read,
// and reports whether there is a place for it.
func (search *traversalSearch) countsSteps(held *shimast.Node) bool {
	analyzer := search.analyzer
	collection := wholeChoice(held)
	read := collection

	if access := collection.Parent; access.Kind == shimast.KindPropertyAccessExpression ||
		access.Kind == shimast.KindElementAccessExpression {
		call := callOf(access)
		if call != nil && access.Flags&shimast.NodeFlagsOptionalChain == noFlags {
			if viewed, _ := analyzer.viewOf(call); viewed != call && skipOuter(viewed) == skipOuter(collection) {
				read = withOuter(call)
			}
		}
	}

	if generator := enclosingFunction(held); generator != nil && makesGenerator(generator) {
		// The steps of a generator run with every reader of it. One that stops and goes
		// on later may add elements meanwhile.
		if !analyzer.knownReadersEnd(generator) {
			return false
		}
	} else if !isInside(held, search.whole) {
		return false
	}

	return analyzer.countsAt(collection, read)
}

// wholeChoice is the outermost expression whose value is the one of an expression, or
// another one of the same kind: values in values ?? [].
func wholeChoice(expression *shimast.Node) *shimast.Node {
	for {
		expression = withOuter(expression)

		switch parent := expression.Parent; parent.Kind {
		case shimast.KindConditionalExpression:
			if parent.AsConditionalExpression().Condition == expression {
				return expression
			}
		case shimast.KindBinaryExpression:
			if !skipsRightSide(parent.AsBinaryExpression().OperatorToken.Kind) {
				return expression
			}
		default:
			return expression
		}

		expression = expression.Parent
	}
}

// countsAt notes the check for the place that reads an iterable: the statement counts
// its rounds, forEach the calls of its callback, and every other place gets an iterator
// that counts its steps.
func (analyzer *Analyzer) countsAt(collection, read *shimast.Node) bool {
	guards := analyzer.guards

	switch parent := read.Parent; parent.Kind {
	case shimast.KindForOfStatement:
		if parent.Expression() != read || isForAwait(parent) {
			return false
		}

		guards.rounds[parent] = collection

		return true
	case shimast.KindYieldExpression:
	case shimast.KindPropertyAccessExpression:
		call := callOf(parent)
		if call == nil || parent.Flags&shimast.NodeFlagsOptionalChain != noFlags {
			return false
		}

		if read == collection {
			isForEach := parent.Name().Text() == forEachMethod && !holdsPause(call)
			guards.callbacks[call] = isForEach

			return isForEach
		}
	case shimast.KindCallExpression:
		name := accessedName(skipOuter(parent.Expression()))
		if name == nil || !analyzer.callsStandardLibrary(parent) ||
			parent.Arguments()[settings.FirstArgument] != read ||
			name.Text() != "from" && name.Text() != "groupBy" {
			return false
		}
	default:
		return false
	}

	guards.steps[read] = collection

	return true
}

// holdsPause reports whether an expression holds an await or a yield, which cannot
// stand in another function.
func holdsPause(expression *shimast.Node) bool {
	return holdsOutsideFunctions(expression, func(node *shimast.Node) bool {
		return node.Kind == shimast.KindAwaitExpression || node.Kind == shimast.KindYieldExpression
	})
}

// knownReadersEnd reports whether every reader of a generator in the program is proven
// to come to its end.
func (analyzer *Analyzer) knownReadersEnd(generator *shimast.Node) bool {
	if known, found := analyzer.guards.readers[generator]; found {
		return known
	}

	analyzer.guards.readers[generator] = true
	ends := analyzer.everyReaderEnds(generator, &readerSearch{visited: map[*shimast.Node]bool{}, allowsOthers: true})
	analyzer.guards.readers[generator] = ends

	return ends
}
