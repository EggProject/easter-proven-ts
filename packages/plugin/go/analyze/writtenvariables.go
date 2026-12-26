package analyze

import (
	"iter"
	"maps"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// writtenVariables are the variables of the modules that some code writes: its
// own ones, and those of the code it runs. Functions that call one another form
// a circle here, and the variables of all of them are found once, when
// somebody asks. As a part of the effects that the rounds of a component compare,
// every round would carry them one call further, and walk every function again.
type writtenVariables struct {
	own  map[*shimast.Symbol]bool
	runs map[*writtenVariables]bool
	// found are all the variables, or nil before they were asked for.
	found map[*shimast.Symbol]bool
}

func newWrittenVariables() *writtenVariables {
	return &writtenVariables{own: map[*shimast.Symbol]bool{}, runs: map[*writtenVariables]bool{}, found: nil}
}

// joins adds the variables that other code writes, also what is found out about
// it later.
func (variables *writtenVariables) joins(other *writtenVariables) {
	if other != variables {
		variables.runs[other] = true
	}
}

// joinedWith are the variables that either code writes.
func (variables *writtenVariables) joinedWith(other *writtenVariables) *writtenVariables {
	if variables == other {
		return variables
	}

	result := newWrittenVariables()
	result.joins(variables)
	result.joins(other)

	return result
}

// all are the variables that the code writes: the same ones for all code that
// runs one another. They are asked for when the effects of the code are finished.
func (variables *writtenVariables) all() map[*shimast.Symbol]bool {
	if variables.found == nil {
		searchComponents(variables,
			func(current *writtenVariables) iter.Seq[*writtenVariables] { return maps.Keys(current.runs) },
			func(current *writtenVariables) bool { return current.found != nil },
			joinVariables)
	}

	return variables.found
}

func joinVariables(component []*writtenVariables) {
	found := map[*shimast.Symbol]bool{}

	for _, member := range component {
		maps.Copy(found, member.own)

		for other := range member.runs {
			maps.Copy(found, other.found)
		}
	}

	for _, member := range component {
		member.found = found
	}
}

// isModuleVariable reports whether a variable is declared outside of every
// function: it stands for the same value in all of them.
func isModuleVariable(symbol *shimast.Symbol) bool {
	return symbol != nil && symbol.ValueDeclaration() != nil && functionAround(symbol.ValueDeclaration()) == nil
}

// writes reports whether a call can write a variable declared outside the
// function.
func (effects *functionEffects) writes(symbol *shimast.Symbol) bool {
	return effects.written[symbol] || effects.variables.all()[symbol]
}

// addWritten records that the function writes a variable declared outside it.
func (effects *functionEffects) addWritten(symbol *shimast.Symbol) {
	if isModuleVariable(symbol) {
		effects.variables.own[symbol] = true
	} else {
		effects.written[symbol] = true
	}
}

// allWritten are the variables declared outside the function that a call can
// write.
func (effects *functionEffects) allWritten() map[*shimast.Symbol]bool {
	if len(effects.written) == settings.EmptyLength {
		return effects.variables.all()
	}

	result := maps.Clone(effects.variables.all())
	maps.Copy(result, effects.written)

	return result
}
