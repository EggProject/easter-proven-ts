package analyze

import (
	"iter"
	"maps"

	shimast "github.com/microsoft/typescript-go/shim/ast"
)

// writtenVariables are the variables of the modules that some code writes: its
// own ones, and those of the code it runs. Functions that call one another form
// a circle here, and the variables of all of them are found once, when
// somebody asks. As a part of the effects that the rounds of a component compare,
// every round would carry them one call further, and walk every function again.
//
// A nil one is for code that never gets a variable, such as code that nobody knows:
// what it can do is said by the other effects.
type writtenVariables struct {
	// own and runs are nil as long as they are empty, as they are for most functions.
	own  map[*shimast.Symbol]bool
	runs map[*writtenVariables]bool
	// found are all the variables, or nil before they were asked for. Code that
	// runs other code shares its set and adds its own variables.
	found *sharedMap[*shimast.Symbol, bool]
}

func newWrittenVariables() *writtenVariables {
	return &writtenVariables{own: nil, runs: nil, found: nil}
}

// joins adds the variables that other code writes, also what is found out about
// it later.
func (variables *writtenVariables) joins(other *writtenVariables) {
	if other == nil || other == variables {
		return
	}

	if variables.runs == nil {
		variables.runs = map[*writtenVariables]bool{}
	}

	variables.runs[other] = true
}

// writes adds a variable that the code itself writes.
func (variables *writtenVariables) writes(symbol *shimast.Symbol) {
	if variables.own == nil {
		variables.own = map[*shimast.Symbol]bool{}
	}

	variables.own[symbol] = true
}

// joinedWith are the variables that either code writes.
func (variables *writtenVariables) joinedWith(other *writtenVariables) *writtenVariables {
	switch {
	case other == nil || variables == other || variables != nil && variables.runs[other]:
		return variables
	case variables == nil:
		return other
	}

	result := newWrittenVariables()
	result.joins(variables)
	result.joins(other)

	return result
}

// all are the variables that the code writes: the same ones for all code that
// runs one another. They are asked for when the effects of the code are finished.
// none is the empty set that every one of these sets comes from.
func (variables *writtenVariables) all(none *sharedMap[*shimast.Symbol, bool]) *sharedMap[*shimast.Symbol, bool] {
	if variables == nil {
		return none
	}

	if variables.found == nil {
		searchComponents(variables,
			func(current *writtenVariables) iter.Seq[*writtenVariables] { return maps.Keys(current.runs) },
			func(current *writtenVariables) bool { return current.found != nil },
			func(component []*writtenVariables) { joinVariables(component, none) })
	}

	return variables.found
}

func joinVariables(component []*writtenVariables, none *sharedMap[*shimast.Symbol, bool]) {
	found := none

	for _, member := range component {
		for other := range member.runs {
			found = unionOf(found, other.found)
		}
	}

	found = found.copied()

	for _, member := range component {
		for symbol := range member.own {
			found.set(symbol, true)
		}
	}

	for _, member := range component {
		member.found = found
	}
}

// unionOf is the larger set with what it lacks of the smaller one. Both share
// most of their parts when the code of one runs that of the other.
func unionOf[Key comparable](first, second *sharedMap[Key, bool]) *sharedMap[Key, bool] {
	if second == nil {
		// Code of the same circle, which has no set yet.
		return first
	}

	if first.length < second.length {
		first, second = second, first
	}

	union := first.copied()
	addMissing(union, second)

	return union
}

// isModuleVariable reports whether a variable is declared outside of every
// function: it stands for the same value in all of them.
func isModuleVariable(symbol *shimast.Symbol) bool {
	return symbol != nil && symbol.ValueDeclaration() != nil && functionAround(symbol.ValueDeclaration()) == nil
}

// writes reports whether a call can write a variable declared outside the
// function.
func (analyzer *Analyzer) writes(effects *functionEffects, symbol *shimast.Symbol) bool {
	return effects.written[symbol] || effects.variables.all(analyzer.noVariables).has(symbol)
}

// addWritten records that the function writes a variable declared outside it.
func (effects *functionEffects) addWritten(symbol *shimast.Symbol) {
	if isModuleVariable(symbol) {
		effects.variables.writes(symbol)
	} else {
		effects.written[symbol] = true
	}
}

// writtenHere are the variables that a call can write and that the code walked names:
// the value of any other one stands in no place that the walk knows. A project can have
// thousands of variables, and each call would ask for all of them.
func (walker *ownershipWalker) writtenHere(effects *functionEffects) []*shimast.Symbol {
	inModules := effects.variables.all(walker.analyzer.noVariables)
	written := maps.Clone(effects.written)

	for _, symbol := range walker.moduleVariables() {
		if inModules.has(symbol) {
			written[symbol] = true
		}
	}

	return inDeclarationOrder(maps.All(written))
}

// moduleVariables are the variables of the modules that the code walked names.
func (walker *ownershipWalker) moduleVariables() []*shimast.Symbol {
	if walker.namedOutside != nil {
		return walker.namedOutside
	}

	walked := walker.function
	if walked == nil {
		walked = walker.file.AsNode()
	}

	named := map[*shimast.Symbol]bool{}

	visitAll(walked, func(node *shimast.Node) {
		if node.Kind != shimast.KindIdentifier {
			return
		}

		if symbol := walker.symbolOf(node); isModuleVariable(symbol) {
			named[symbol] = true
		}
	})

	// An empty answer is one, too.
	walker.namedOutside = append([]*shimast.Symbol{}, inDeclarationOrder(maps.All(named))...)

	return walker.namedOutside
}
