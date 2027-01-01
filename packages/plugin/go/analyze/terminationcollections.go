package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// This file decides whether every round of a loop takes a key out of a Set or a Map to which the
// loop adds none. The size is an integer that is not negative, so it cannot fall for ever. The key is
// the first one that the collection has in this round: delete finds it
// (https://tc39.es/ecma262/multipage/keyed-collections.html#sec-set.prototype.delete), or the
// collection has lost a key in this round before. The emitted code checks that the size has fallen.

const (
	clearMethod  = "clear"
	deleteMethod = "delete"
	resultValue  = "value"
)

// takenKeys is a Set or a Map that a loop is asked to make smaller.
type takenKeys struct {
	takenList

	// isFilled says that a fact of every round shows that the collection has a key.
	isFilled bool
}

// takesFromCollection reports whether every round of a loop makes the Set or the Map smaller whose
// size a fact of its condition reads.
func (prover *prover) takesFromCollection(loop *shimast.Node, fact shownFact) bool {
	analyzer := prover.analyzer
	found := analyzer.growthIn(loop)

	read, isFilled := prover.sizeOf(found, fact)
	if read == nil || outerAssertion(read.Expression()) != nil {
		return false
	}

	taken := &takenKeys{
		takenList: takenList{prover: prover, found: found, list: skipOuter(read.Expression()), isOpen: false},
		isFilled:  isFilled,
	}

	return analyzer.isKeyed(taken.list) && analyzer.replacedOperationOf(taken.list) == "" &&
		found.keepsValue(taken.list) && taken.getsNoKey() &&
		analyzer.everyRound(loop, func(node *shimast.Node) bool {
			return taken.isDeletion(node) || taken.isEmptying(node)
		}) && taken.checksFall(read)
}

// sizeOf is the size that a side of a fact reads, or nil, and whether the fact shows that the
// collection is not empty.
func (prover *prover) sizeOf(found *growth, fact shownFact) (*shimast.Node, bool) {
	switch {
	case !fact.compares():
		if isSizeRead(fact.left) {
			return fact.left, fact.relation == isTruthy || isWrittenZero(fact.right)
		}
	case isSizeRead(fact.right):
		least := float64(settings.Zero)
		if fact.relation == isAtMost {
			least = nextElement
		}

		return fact.right, prover.isAtLeast(found, fact.left, least)
	case isSizeRead(fact.left):
		return fact.left, false
	default:
	}

	return nil, false
}

// isSizeRead reports whether an expression, which can be nil, reads a member with the name size.
func isSizeRead(expression *shimast.Node) bool {
	return expression != nil && expression.Kind == shimast.KindPropertyAccessExpression &&
		expression.Name().Text() == sizeName
}

// isKeyed reports whether the type of an expression is a Set or a Map of the library.
func (analyzer *Analyzer) isKeyed(expression *shimast.Node) bool {
	kinds := analyzer.collectionsOf(analyzer.checker.GetTypeAtLocation(expression))

	return len(kinds) > settings.EmptyLength &&
		!slices.ContainsFunc(kinds, func(kind collection) bool { return kind != keyedCollection })
}

// getsNoKey reports whether no code of the loop adds a key to the collection.
func (taken *takenKeys) getsNoKey() bool {
	analyzer := taken.prover.analyzer
	parts := partsOfLoop(taken.found.loop)
	code := slices.DeleteFunc(
		[]*shimast.Node{parts.condition, parts.body, parts.between},
		func(part *shimast.Node) bool { return part == nil },
	)

	isShared := !analyzer.isHeldAlone(analyzer.rootOf(taken.list))
	if isShared && !taken.readersAddNoKey(code) {
		return false
	}

	// The emitted code counts what other code adds while the loop waits.
	added, isOpen := analyzer.addsKey(taken.found.loop, taken.list, code)
	taken.isOpen = isOpen || isShared && analyzer.runsOthers(code, taken.found.loop)

	return added == nil
}

// addsKey is code that a node runs and that adds a key to a collection, or nil, and whether it calls a
// function that code outside of the program gives, which can add one.
func (analyzer *Analyzer) addsKey(
	whole, held *shimast.Node, code []*shimast.Node,
) (*shimast.Node, bool) {
	search := &traversalSearch{
		analyzer: analyzer, whole: whole, code: code, others: false,
		generators: map[*shimast.Node]bool{}, present: nil, reader: nil,
		lent: map[*shimast.Symbol]*shimast.Node{}, isShared: false, started: nil,
		longest: settings.Zero,
	}

	growth := search.newGrowthSearch(held, analyzer.rootOf(held))
	added := growth.additionIn(code)

	return added, growth.open != nil
}

// addsNoKey reports whether no code that a node runs can add a key to a collection.
func (analyzer *Analyzer) addsNoKey(whole, held *shimast.Node, code []*shimast.Node) bool {
	added, isOpen := analyzer.addsKey(whole, held, code)

	return added == nil && !isOpen
}

// readersAddNoKey reports whether no reader of the generator around the loop adds a key while the
// generator waits at a yield: the program shows all code that each of them runs there. The emitted
// code stops a reader of another program that adds one.
func (taken *takenKeys) readersAddNoKey(code []*shimast.Node) bool {
	if !slices.ContainsFunc(code, holdsYield) {
		return true
	}

	analyzer := taken.prover.analyzer

	generator := outerFunction(taken.found.loop)
	if generator == nil || generator.ModifierFlags()&shimast.ModifierFlagsAsync != noFlags {
		return false
	}

	return analyzer.everyReader(generator, map[*shimast.Node]bool{}, func(call *shimast.Node) bool {
		read, isRead := analyzer.codeOfReader(call)
		held := taken.heldByReader(call, generator)

		return isRead && held != nil && withOuter(call).Parent.Kind != shimast.KindYieldExpression &&
			!slices.ContainsFunc(read, holdsYield) && !analyzer.runsOthers(read, nil) &&
			analyzer.addsNoKey(withOuter(call).Parent, held, read)
	})
}

// heldByReader is the expression that stands for the collection where a reader calls the generator:
// the argument for a parameter, and the same name for a variable outside of every function, or nil.
func (taken *takenKeys) heldByReader(call, generator *shimast.Node) *shimast.Node {
	analyzer := taken.prover.analyzer

	variable := analyzer.variableOf(taken.list)
	if variable == nil || variable.ValueDeclaration() == nil {
		return nil
	}

	declaration := variable.ValueDeclaration()
	if outerFunction(declaration) == nil {
		return taken.list
	}

	if !slices.Contains(parametersOf(generator), declaration) {
		return nil
	}

	held, _ := analyzer.valueGiven(call, declaration)

	return held
}

// isDeletion reports whether a node deletes the first key that the collection has in this round.
func (taken *takenKeys) isDeletion(node *shimast.Node) bool {
	if !taken.deletes(node) {
		return false
	}

	key := taken.prover.analyzer.variableOf(node.Arguments()[settings.FirstArgument])

	return key != nil && repeatsIn(taken.found.loop, key.ValueDeclaration()) &&
		taken.isFirstKey(key.ValueDeclaration()) && (taken.isFilled || taken.isPresent(key))
}

// deletes reports whether a node calls the delete of the library on the collection.
func (taken *takenKeys) deletes(node *shimast.Node) bool {
	receiver := taken.prover.analyzer.receiverOf(node, deleteMethod)

	return receiver != nil && taken.isList(receiver) && len(node.Arguments()) == singleArgument
}

// isPresent reports whether a fact of every round shows that a key is there. Without one the
// iterator gives undefined, because the collection is empty.
func (taken *takenKeys) isPresent(key *shimast.Symbol) bool {
	prover := taken.prover

	return slices.ContainsFunc(prover.analyzer.factsOfRound(taken.found.loop), func(fact shownFact) bool {
		return prover.givenVariable(fact, prover.isUndefinedName) == key
	})
}

// isFirstKey reports whether a declaration gives a constant the first key of the collection, as
// const key = map.keys().next().value and const [key] = set do.
func (taken *takenKeys) isFirstKey(declaration *shimast.Node) bool {
	if declaration.Kind == shimast.KindBindingElement {
		return taken.isFirstOfPattern(declaration)
	}

	if !isNamedConstant(declaration) {
		return false
	}

	value := skipOuter(declaration.Initializer())
	if value.Kind != shimast.KindPropertyAccessExpression || value.Name().Text() != resultValue {
		return false
	}

	iterator := taken.prover.analyzer.receiverOf(skipOuter(value.Expression()), nextName)

	return iterator != nil && taken.isMadeOfKeys(iterator)
}

// isFirstOfPattern is isFirstKey for an element of a pattern.
func (taken *takenKeys) isFirstOfPattern(element *shimast.Node) bool {
	pattern := element.Parent
	if pattern.Kind != shimast.KindArrayBindingPattern || pattern.Elements()[settings.FirstElement] != element ||
		element.Initializer() != nil || element.AsBindingElement().DotDotDotToken != nil ||
		pattern.Parent.Kind != shimast.KindVariableDeclaration || !isConstantDeclaration(pattern.Parent) ||
		pattern.Parent.Initializer() == nil {
		return false
	}

	return taken.givesKeys(pattern.Parent.Initializer())
}

// givesKeys reports whether the elements of an expression are the keys of the collection.
func (taken *takenKeys) givesKeys(expression *shimast.Node) bool {
	return taken.isList(expression) && taken.isSet() || taken.isMadeOfKeys(expression)
}

// isMadeOfKeys reports whether an expression makes a new iterator over the keys of the collection.
func (taken *takenKeys) isMadeOfKeys(expression *shimast.Node) bool {
	analyzer := taken.prover.analyzer
	call := skipOuter(expression)

	receiver := analyzer.receiverOf(call, keysMethod)
	if receiver == nil && taken.isSet() {
		receiver = analyzer.receiverOf(call, valuesMethod)
	}

	return receiver != nil && taken.isList(receiver)
}

// isSet reports whether the collection is a Set, whose elements are its keys.
func (taken *takenKeys) isSet() bool {
	members := presentMembers(taken.prover.analyzer.checker.GetTypeAtLocation(taken.list))

	return !slices.ContainsFunc(members, func(member *shimchecker.Type) bool {
		return member.Symbol() == nil || member.Symbol().Name() != setTypeName
	})
}

// isEmptying reports whether a node is set.clear(), or for (const key of set) { set.delete(key); ... },
// which deletes a key when the collection has one.
func (taken *takenKeys) isEmptying(node *shimast.Node) bool {
	if !taken.isFilled {
		return false
	}

	if receiver := taken.prover.analyzer.receiverOf(node, clearMethod); receiver != nil {
		return taken.isList(receiver)
	}

	return node.Kind == shimast.KindForOfStatement && !isForAwait(node) && !isCaught(node, taken.found.loop) &&
		taken.givesKeys(node.Expression()) && taken.deletesFirst(node.AsForInOrOfStatement())
}

// deletesFirst reports whether the first round of for (const key of set) deletes the key, on each way
// through its code.
func (taken *takenKeys) deletesFirst(loop *shimast.ForInOrOfStatement) bool {
	if loop.Initializer.Kind != shimast.KindVariableDeclarationList {
		return false
	}

	declaration := loop.Initializer.AsVariableDeclarationList().Declarations.Nodes[settings.FirstElement]

	key := taken.prover.analyzer.variableOf(declaration.Name())
	if key == nil || !isConstant(key) {
		return false
	}

	round := taken.prover.analyzer.newPathSearch(func(part *shimast.Node) bool {
		return taken.deletes(part) &&
			taken.prover.analyzer.variableOf(part.Arguments()[settings.FirstArgument]) == key
	}).in(loop.Statement)

	return !round.falls && len(round.breaks) == settings.EmptyLength && len(round.continues) == settings.EmptyLength
}

// takesFirstPlainly reports whether a pattern such as const [key] = set takes the elements of a list,
// a Set or a Map with the steps of the library.
func (analyzer *Analyzer) takesFirstPlainly(pattern *shimast.Node) bool {
	declaration := pattern.Parent
	if declaration.Kind != shimast.KindVariableDeclaration || declaration.Initializer() == nil {
		return false
	}

	return analyzer.stepsPlainly(declaration.Initializer()) || analyzer.givesListIterator(declaration.Initializer())
}
