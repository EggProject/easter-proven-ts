package smt

import (
	"math"
	"slices"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// calculation is what the value of a constant is made from, where a hypothesis says it.
type calculation struct {
	compute func(values []any) any
	terms   []Term
}

// calculations are those of the constants that have one. None of them needs its own constant.
type calculations map[string]*calculation

// calculationsOf reads them from the hypotheses. A search that guesses such a constant beside what
// it is made from finds no values: only one guess in very many fits.
func calculationsOf(search *evidence, hypotheses []Term) calculations {
	result := calculations{}

	for index := range hypotheses {
		name, found := search.calculationIn(&hypotheses[index])
		if found != nil && result[name] == nil && !result.needs(found, name) {
			result[name] = found
		}
	}

	return result
}

// calculationIn is the constant that a hypothesis defines and its calculation, or nil: the result
// of the operator %, and the constant on the left side of an equality.
func (search *evidence) calculationIn(hypothesis *Term) (string, *calculation) {
	if found := hypothesis.madeFrom().remainder; found != nil {
		return found.result.Text, &calculation{
			compute: ofTwo(math.Mod), terms: []Term{found.dividend, found.divisor},
		}
	}

	head, sides := search.partsOf(hypothesis.Text)
	if head != listSame || !search.floats[sides[settings.FirstArgument]] {
		return "", nil
	}

	defined := *hypothesis
	defined.Text = sides[settings.SecondArgument]

	return sides[settings.FirstArgument], &calculation{
		compute: func(values []any) any { return values[settings.FirstElement] }, terms: []Term{defined},
	}
}

// needs reports whether a calculation rests on a constant, also through other calculations.
func (known calculations) needs(asked *calculation, name string) bool {
	return slices.ContainsFunc(asked.terms, func(term Term) bool {
		return slices.Contains(known.symbolsOf(term), name)
	})
}

// symbolsOf are the symbols of a term, and those of what its constants are calculated from.
func (known calculations) symbolsOf(term Term) []string {
	symbols := Symbols(term)
	isRead := map[string]bool{}

	// The list grows while it is read.
	for index := settings.FirstElement; index < len(symbols); index++ {
		symbol := symbols[index]

		if found := known[symbol]; found != nil && !isRead[symbol] {
			for _, part := range found.terms {
				symbols = append(symbols, Symbols(part)...)
			}
		}

		isRead[symbol] = true
	}

	return symbols
}
