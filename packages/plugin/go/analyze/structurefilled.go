package analyze

import (
	"cmp"
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// A variable that holds a list says with its first value only what the list held then. The list holds
// besides everything that a place puts into it
// (https://tc39.es/ecma262/multipage/indexed-collections.html#sec-array.prototype.push), and a variable
// of let every value that an assignment gives it. So a path to such a variable leads to all of these
// values. What a list already held can go into it again: it was a part before, so it is one now.

// filledContents is what a variable that holds a list gets after its declaration.
type filledContents struct {
	// growths are the calls and the assignments to an element that put values into the list.
	growths []listGrowth
	// others are the places that use the list for something else.
	others []*shimast.Node
	// isKnown says that nothing else can put a value into the list.
	isKnown bool
}

// listGrowth is a place that puts values into a list, or that gives a variable another list.
type listGrowth struct {
	place  *shimast.Node
	values *handedParts
	// run is the call of a function that puts values into the list, which it gets as the parameter.
	run       *graphRun
	parameter *shimast.Node
	// isAssigned says that the place gives the variable another list.
	isAssigned bool
	// isRepeated says that the place puts the same value into the list more than once.
	isRepeated bool
}

// filledBy is what a variable gets after its declaration.
func (found *structures) filledBy(symbol *shimast.Symbol) *filledContents {
	if known, isKnown := found.filled[symbol]; isKnown {
		return known
	}

	filled := &filledContents{growths: nil, others: nil, isKnown: false}
	found.filled[symbol] = filled

	places, isKnown := found.analyzer.placesNaming(symbol)
	filled.isKnown = isKnown && isDeclaredOnce(symbol)

	for _, mention := range usesAmong(places) {
		filled.add(mention, found.growthAt(mention))
	}

	// madeSet has judged the other uses of a Set.
	filled.isKnown = filled.isKnown &&
		(found.madeSet(symbol) != nil || found.changesList(symbol, filled.others, false, nil) == nil)

	return filled
}

// add sorts a use of the list, with what it puts there.
func (filled *filledContents) add(mention *shimast.Node, growth *listGrowth) {
	switch {
	case growth == nil && isWriteTarget(mention):
		filled.isKnown = false
	case growth == nil:
		filled.others = append(filled.others, mention)
	default:
		filled.growths = append(filled.growths, *growth)
		filled.isKnown = filled.isKnown && (growth.values != nil || growth.parameter != nil)

		if growth.isRepeated {
			// fill gives the list itself.
			filled.others = append(filled.others, growth.place)
		}
	}
}

// growthAt is what the place that names a list puts into it, or nil when the place puts nothing there.
func (found *structures) growthAt(mention *shimast.Node) *listGrowth {
	if isWriteTarget(mention) {
		value, _ := writtenValue(mention)
		if value == nil {
			return nil
		}

		return &listGrowth{
			place: withOuter(mention).Parent, values: allOf(found.handedBy(value)), isAssigned: true, isRepeated: false,
			run: nil, parameter: nil,
		}
	}

	if growth := found.growthInHelper(mention); growth != nil {
		return growth
	}

	place := cmp.Or(found.addedToSet(mention), found.growthBy(mention))
	if place == nil {
		return nil
	}

	growth := &listGrowth{
		place: place, values: nil, run: nil, parameter: nil, isAssigned: false,
		isRepeated: isMethodCall(place, fillMethod),
	}

	if place.Kind == shimast.KindCallExpression {
		growth.values = found.handedOfList(valuesGiven(place))
	} else if value, _ := writtenValue(withOuter(mention).Parent); value != nil {
		growth.values = found.handedOfList([]*shimast.Node{value})
	}

	return growth
}

// holdsList reports whether a variable can hold a list, or a Set that is as good as one (madeSet),
// whatever an assertion makes of its first value.
func (found *structures) holdsList(symbol *shimast.Symbol) bool {
	analyzer, declaration := found.analyzer, symbol.ValueDeclaration()

	switch {
	case isRestOfObject(declaration):
		return false
	case found.madeSet(symbol) != nil,
		analyzer.mayHoldList(shimchecker.Checker_getTypeOfSymbol(analyzer.checker, symbol)):
		return true
	}

	return declaration.Kind == shimast.KindVariableDeclaration && declaration.Initializer() != nil &&
		analyzer.mayHoldList(analyzer.checker.GetTypeAtLocation(skipOuter(declaration.Initializer())))
}

// keepsOwnList reports whether the callback of a method leaves the list alone that it gets behind the
// element. A list that is made for the call has no name that shows it.
func (found *structures) keepsOwnList(call, list *shimast.Node) bool {
	search := found.newListSearch(false)
	if skipOuter(call.Expression()).Kind != shimast.KindPropertyAccessExpression ||
		skipOuter(skipOuter(call.Expression()).Expression()) != skipOuter(list) || !search.givesListOn(call) {
		return true
	}

	search.intoLastParameter(call, accessedName(skipOuter(call.Expression())).Text())

	return search.run() == nil
}

// ofList is the path to the values that a variable with a list has, or nil. The path to its first value
// is asked for only when it is needed.
func (search *stepSearch) ofList(symbol *shimast.Symbol, first func() *structuralPath) *structuralPath {
	declaration := symbol.ValueDeclaration()
	filled := search.found.filledBy(symbol)

	switch {
	case !filled.isKnown || declaration.Kind == shimast.KindVariableDeclaration && !isBlockVariable(declaration):
		return nil
	case len(filled.growths) == settings.EmptyLength:
		return first()
	case slices.Contains(search.followed, declaration):
		return whatItHeld(declaration)
	default:
		return search.ofFilled(declaration, filled, first)
	}
}

// ofFilled is ofList for a list that gets something after its declaration.
func (search *stepSearch) ofFilled(
	declaration *shimast.Node, filled *filledContents, first func() *structuralPath,
) *structuralPath {
	outer := *search
	search.isInBranch, search.isInList, search.isSpread, search.isFilled = false, false, false, false

	defer func() { *search = outer }()

	path := &filledPath{list: declaration, path: nil, mayBeEmpty: false}
	if search.found.startsEmpty(declaration) {
		path.mayBeEmpty = true
	} else if path.path = first(); path.path == nil {
		return nil
	}

	search.followed = append(slices.Clone(outer.followed), declaration)

	for _, growth := range filled.growths {
		if !path.with(growth, search.growing(growth, declaration)) {
			return nil
		}
	}

	return search.closed(path, filled)
}

// startsEmpty reports whether a variable has no value, or an empty list, where it is declared.
func (found *structures) startsEmpty(declaration *shimast.Node) bool {
	return declaration.Kind == shimast.KindVariableDeclaration &&
		declaration.Parent.Kind == shimast.KindVariableDeclarationList &&
		declaration.Parent.Parent.Kind != shimast.KindForOfStatement &&
		(declaration.Initializer() == nil || found.hasNoParts(declaration.Initializer()) ||
			found.startsEmptySet(declaration))
}

// growing is the path to what one place puts into a list, or nil.
func (search *stepSearch) growing(growth listGrowth, declaration *shimast.Node) *structuralPath {
	if growth.parameter != nil {
		return search.byHelper(growth, declaration)
	}

	path := search.ofSources(growth.values)
	if path == nil {
		if growth.values.givesNothing() {
			return whatItHeld(declaration)
		}

		return nil
	}

	if path.root == nil {
		return path
	}

	given := *path
	if growth.isRepeated || !isInline(growth.place, declaration) ||
		!search.found.isGivenOnce(growth.place, blockOf(declaration), path) {
		given.times = settings.EmptyLength
	}

	return &given
}

// givesNothing reports whether none of the values has parts.
func (sources *handedParts) givesNothing() bool {
	return sources.unknown == nil && !slices.ContainsFunc(sources.all, func(part handedPart) bool {
		return part.kind != handsNothing
	})
}

// isInline reports whether a place stands in the function of a declaration, or in functions that stand
// in the arguments of calls there. isGivenOnce knows how often these run.
func isInline(place, declaration *shimast.Node) bool {
	for outer := place; outer != blockOf(declaration); outer = outer.Parent {
		if outer == nil || shimast.IsFunctionLike(outer) && !isFunctionExpression(outer) {
			return false
		}
	}

	return true
}

// blockOf is the code in which a variable has the same value: what stands around its declaration.
func blockOf(declaration *shimast.Node) *shimast.Node {
	if declaration.Kind == shimast.KindParameter {
		return declaration.Parent
	}

	block := declaration.Parent
	for block.Parent != nil && block.Kind != shimast.KindBlock && !shimast.IsFunctionLike(block) {
		block = block.Parent
	}

	return block
}

// filledPath joins the paths to all values that a list gets.
type filledPath struct {
	list *shimast.Node
	path *structuralPath
	// mayBeEmpty says that the variable can hold a list that never got an element, and no part was
	// read for it.
	mayBeEmpty bool
}

// with adds the path to what a place puts into the list, and reports false when it does not fit.
func (filled *filledPath) with(growth listGrowth, given *structuralPath) bool {
	if given == nil {
		return false
	}

	filled.mayBeEmpty = filled.mayBeEmpty || growth.isAssigned

	if given.isOnly(filled.list) {
		// The list has these elements already. A second copy of them is only not counted.
		if !growth.isAssigned && filled.path != nil {
			filled.path = filled.path.uncounted()
		}

		return true
	}

	added := filled.added(growth, given)
	if filled.path != nil {
		added = filled.path.and(added)
	}

	filled.path = added

	return added != nil
}

// added is the path to the values that a list did not hold before.
func (filled *filledPath) added(growth listGrowth, given *structuralPath) *structuralPath {
	added := *given
	// The place may never run.
	added.isRead, added.held = false, nil

	if given.held != nil && (!growth.isAssigned || given.held != filled.list) {
		added.times = settings.EmptyLength
	}

	return &added
}

// closed is the path to a list that gets nothing further. The root has to be the variable of the run
// that made the list, because another run has another root.
func (search *stepSearch) closed(filled *filledPath, contents *filledContents) *structuralPath {
	path := filled.path
	if path == nil || path.root == nil || !isInside(filled.list, scopeOf(path.root)) {
		return nil
	}

	closed := *path
	closed.isRead = path.isRead && !filled.mayBeEmpty
	closed.isLower = path.isLower && (closed.isRead || search.isObjectBefore(path.root, filled.list, contents))
	closed.through = slices.DeleteFunc(slices.Clone(path.through), func(variable *shimast.Node) bool {
		return !isInside(filled.list, roundWith(variable))
	})

	return &closed
}

// scopeOf is the code in which a variable has one value.
func scopeOf(root *shimast.Symbol) *shimast.Node { return blockOf(root.ValueDeclaration()) }

// roundWith is the loop or the callback whose every run gives a variable another value.
func roundWith(variable *shimast.Node) *shimast.Node {
	if variable.Kind == shimast.KindParameter || variable.Parent == nil {
		return variable.Parent
	}

	return variable.Parent.Parent
}

// isObjectBefore reports whether a root is an object before anything reads a list. An empty list is
// lower than it then.
func (search *stepSearch) isObjectBefore(
	root *shimast.Symbol, list *shimast.Node, contents *filledContents,
) bool {
	if search.mayBeList(root) {
		return false
	}

	if search.found.isObjectAt(root.ValueDeclaration().Name()) {
		return true
	}

	return slices.ContainsFunc(contents.growths, func(growth listGrowth) bool {
		place := search.found.askedBefore(root, list, growth.place)
		isEarlier := func(use *shimast.Node) bool { return !isReadBehind(use, place, list) }

		return place != nil && search.found.isObjectAt(place) && !slices.ContainsFunc(contents.others, isEarlier)
	})
}

// askedBefore is the name of a root that runs in front of a growth whenever the block of the list runs,
// or nil.
func (found *structures) askedBefore(root *shimast.Symbol, list, growth *shimast.Node) *shimast.Node {
	block := blockOf(list)

	statement := growth
	for statement != nil && statement.Parent != block {
		statement = statement.Parent
	}

	if statement == nil {
		return nil
	}

	place := firstPart(statement, func(node *shimast.Node) bool {
		return node.Kind == shimast.KindIdentifier && found.analyzer.valueSymbol(node) == root
	})
	if place == nil || !runsWith(place, statement) {
		return nil
	}

	return place
}

// runsWith reports whether every run of a statement evaluates a place in it.
func runsWith(place, statement *shimast.Node) bool {
	for node := place; node != statement; node = node.Parent {
		if !evaluatesPart(node.Parent, node) {
			return false
		}
	}

	return true
}

// evaluatesPart reports whether a node evaluates one of its parts whenever it runs.
func evaluatesPart(node, part *shimast.Node) bool {
	switch node.Kind {
	case shimast.KindForOfStatement, shimast.KindIfStatement, shimast.KindWhileStatement:
		return node.Expression() == part
	case shimast.KindBinaryExpression:
		return node.AsBinaryExpression().Left == part
	case shimast.KindPropertyAccessExpression, shimast.KindExpressionStatement,
		shimast.KindParenthesizedExpression, shimast.KindNonNullExpression, shimast.KindPrefixUnaryExpression:
		return true
	case shimast.KindCallExpression:
		return node.Flags&shimast.NodeFlagsOptionalChain == noFlags
	default:
		return false
	}
}

// isReadBehind reports whether a use of a list runs behind a place. A function that is declared
// with its name can run before.
func isReadBehind(use, place, list *shimast.Node) bool {
	return sourceFileOf(use) == sourceFileOf(place) && use.Pos() > place.End() && isInline(use, list)
}

// whatItHeld is the path to the values that a list, or the first parameter of the callback of reduce,
// has already.
func whatItHeld(list *shimast.Node) *structuralPath {
	return &structuralPath{
		root: nil, names: nil, through: nil, isLower: true, isRead: false, times: singleArgument, held: list,
	}
}

// isOnly reports whether a path leads to nothing but what a list held.
func (path *structuralPath) isOnly(list *shimast.Node) bool {
	return path.root == nil && path.held == list && len(path.names) == settings.EmptyLength
}

func (path *structuralPath) uncounted() *structuralPath {
	uncounted := *path
	uncounted.times = settings.EmptyLength

	return &uncounted
}

// behind is the path to what a callback gave over all its runs: what it had before came from its own
// earlier runs.
func (path *structuralPath) behind(callback *shimast.Node) *structuralPath {
	if path.held == callback {
		path.held = nil
	}

	return path
}
