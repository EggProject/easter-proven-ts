package analyze

import (
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/predicate"
)

// libraryDefinition is what the library declares as Contract<base, condition>.
type libraryDefinition struct {
	name      string
	condition string
	base      predicate.Base
}

// libraryDefinitions are the contracts of the library, ordered by name. They stand here as
// well as in packages/types, because a program that never imports the library does not
// have its declarations, and the same code has to have the same proof there. A test
// compares the two.
func libraryDefinitions() []libraryDefinition {
	const (
		isInteger = "Number.isInteger(value)"
		isFinite  = "Number.isFinite(value)"
		largest   = " && value <= 9007199254740991"
		smallest  = " && value >= -9007199254740991"
		above     = " && value > 0"
		atLeast   = " && value >= 0"
		below     = " && value < 0"
		atMost    = " && value <= 0"
	)

	return []libraryDefinition{
		{name: "NegativeInteger", base: predicate.BaseNumber, condition: isInteger + below + smallest},
		{name: "NegativeNumber", base: predicate.BaseNumber, condition: isFinite + below},
		{name: "NegativeOrZeroInteger", base: predicate.BaseNumber, condition: isInteger + atMost + smallest},
		{name: "NegativeOrZeroNumber", base: predicate.BaseNumber, condition: isFinite + atMost},
		{name: "NonEmptyString", base: predicate.BaseString, condition: "value.length > 0"},
		{name: "Percent", base: predicate.BaseNumber, condition: "value >= 0 && value <= 100"},
		{name: "PositiveInteger", base: predicate.BaseNumber, condition: isInteger + above + largest},
		{name: "PositiveNumber", base: predicate.BaseNumber, condition: isFinite + above},
		{name: "PositiveOrZeroInteger", base: predicate.BaseNumber, condition: isInteger + atLeast + largest},
		{name: "PositiveOrZeroNumber", base: predicate.BaseNumber, condition: isFinite + atLeast},
	}
}

// libraryContracts are the contracts of the library, ordered by name: the conditions among
// which loop invariants are searched.
func (analyzer *Analyzer) libraryContracts() []*Contract {
	if analyzer.library == nil {
		for _, definition := range libraryDefinitions() {
			parsed, parseError := predicate.Parse(definition.condition, definition.base)
			analyzer.library = append(analyzer.library, &Contract{
				Name: definition.name, Primitive: definition.base.String(),
				Predicate: parsed, DefinitionError: parseError,
			})
		}
	}

	return analyzer.library
}
