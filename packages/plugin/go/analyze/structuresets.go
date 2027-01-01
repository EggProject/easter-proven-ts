package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// A Set that a constant holds from new Set(list) or new Set() on, and that the program only fills
// with add, asks and reads in a loop, holds the elements of the list and what add gave it, each once
// (https://tc39.es/ecma262/multipage/keyed-collections.html#sec-set-objects). So a walk goes through it
// as through a list with these elements. Any other use of the Set could give it to code that adds
// something else, so the walk stays unproven behind one.

// madeSet is the call new Set(...) that makes the Set of a constant, or nil when the variable holds
// none, or when a use of the Set is not one of those that the search knows.
func (found *structures) madeSet(symbol *shimast.Symbol) *shimast.Node {
	if !isDeclaredOnce(symbol) || !isConstant(symbol) || symbol.ValueDeclaration().Initializer() == nil {
		return nil
	}

	made := skipOuter(symbol.ValueDeclaration().Initializer())
	if !found.makesSet(made) || found.analyzer.replacedOperationOf(made) != "" || !found.isUsedAsSet(symbol) {
		return nil
	}

	return made
}

// isUsedAsSet reports whether the program shows every use of a Set, and none can give it to other code.
func (found *structures) isUsedAsSet(symbol *shimast.Symbol) bool {
	places, isKnown := found.analyzer.placesNaming(symbol)

	return isKnown && all(usesAmong(places), usesSetPlainly)
}

// usesSetPlainly reports whether a use of a Set adds a value to it, takes one away, asks for one, reads
// its size, or reads its elements in a loop or in a spread.
func usesSetPlainly(mention *shimast.Node) bool {
	place := withOuter(mention)
	parent := place.Parent

	switch parent.Kind {
	case shimast.KindForOfStatement:
		return parent.Expression() == place && !isForAwait(parent)
	case shimast.KindSpreadElement:
		return true
	case shimast.KindPropertyAccessExpression:
		return parent.Expression() == place && callsSetPlainly(parent)
	default:
		return false
	}
}

// callsSetPlainly is usesSetPlainly for a member of the Set. The result of add is the Set itself, so
// nothing may use it.
func callsSetPlainly(access *shimast.Node) bool {
	name, call := access.Name().Text(), callOf(access)
	if call == nil {
		return name == sizeName && !isWriteTarget(access)
	}

	switch name {
	case hasMethod, deleteMethod, clearMethod:
		return true
	case addMethod:
		return isDiscarded(call) && len(call.Arguments()) == singleArgument &&
			!isSpread(call.Arguments()[settings.FirstArgument])
	default:
		return false
	}
}

// addedToSet is the call that adds a value to the Set of a constant, for the name of the Set in front of
// it, or nil.
func (found *structures) addedToSet(mention *shimast.Node) *shimast.Node {
	access := withOuter(mention).Parent
	if access.Kind != shimast.KindPropertyAccessExpression || access.Name().Text() != addMethod ||
		found.madeSet(found.analyzer.valueSymbol(mention)) == nil {
		return nil
	}

	return callOf(access)
}

// startsEmptySet reports whether a constant holds new Set() where it is declared.
func (found *structures) startsEmptySet(declaration *shimast.Node) bool {
	made := found.madeSet(declaration.Symbol())

	return made != nil && len(made.Arguments()) == settings.EmptyLength
}

// set follows what the Set of a constant got when it was made, and what the program adds to it. Nothing
// else holds the Set, so it is no part of its own elements.
func (search *valueSearch) set(symbol *shimast.Symbol, made *shimast.Node) {
	search.from(made, search.found.iterated(made))

	for _, mention := range search.placesOf(symbol) {
		if added := search.found.addedToSet(mention); added != nil {
			search.givenBy(added)
		}
	}
}

// ofFirst is the path to what a variable with a list or a Set has where it is declared, or nil.
func (search *stepSearch) ofFirst(declaration *shimast.Node) *structuralPath {
	made := search.found.madeSet(declaration.Symbol())
	if made == nil {
		return search.ofDeclaration(declaration)
	}

	outer := search.followed
	if slices.Contains(outer, declaration) {
		return nil
	}

	search.followed = append(slices.Clone(outer), declaration)

	defer func() { search.followed = outer }()

	sources := search.found.iterated(made)
	sources.isList = true

	return search.ofSources(sources)
}
