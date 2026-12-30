package analyze

import (
	"math"
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
)

// A file of a package can be a whole library in one line, in which thousands of variables
// have the same short name. A question about one of them that walks all uses of the name, or
// that is asked again for each place, takes the square of the time. This file keeps the
// uses and the answers.

// nameInFile is a text that names variables in a file.
type nameInFile struct {
	file *shimast.SourceFile
	name string
}

// usesOfText are the uses of one text as a name of variables in a file.
type usesOfText struct {
	// ofSymbol are the uses of each variable, without the names of members.
	ofSymbol map[*shimast.Symbol][]*shimast.Node
	// isExported reports whether the file exports a variable with the text, as in export { price }.
	isExported bool
}

// usesOfTextOf are the uses of the text of a name in its file.
func (common *commonFiles) usesOfTextOf(name *shimast.Node) *usesOfText {
	asked := nameInFile{file: sourceFileOf(name), name: name.Text()}
	if known, isKnown := common.uses[asked]; isKnown {
		return known
	}

	uses := &usesOfText{ofSymbol: map[*shimast.Symbol][]*shimast.Node{}, isExported: false}

	for _, use := range common.analyzer.usesIn(asked.file).written[asked.name] {
		uses.isExported = uses.isExported || use.Parent.Kind == shimast.KindExportSpecifier

		if !isNameOfMember(use) {
			symbol := common.analyzer.symbolOfUse(use)
			uses.ofSymbol[symbol] = append(uses.ofSymbol[symbol], use)
		}
	}

	common.uses[asked] = uses

	return uses
}

// usesOfVariable are the uses of the variable that a name stands for, also its declaration.
func (analyzer *Analyzer) usesOfVariable(name *shimast.Node) []*shimast.Node {
	return analyzer.common.usesOfTextOf(name).ofSymbol[analyzer.symbolOfUse(name)]
}

// usesInside are the uses of a text in a function, in the order of the file.
func (analyzer *Analyzer) usesInside(function *shimast.Node, name string) []*shimast.Node {
	uses := analyzer.usesIn(sourceFileOf(function)).written[name]
	first, _ := slices.BinarySearchFunc(uses, function.Pos(), comparePosition)
	behind, _ := slices.BinarySearchFunc(uses, function.End(), comparePosition)

	return uses[first:behind]
}

func comparePosition(use *shimast.Node, position int) int {
	return use.Pos() - position
}

// variableAnswers keeps the answers to one question about variables. The answer for a
// variable that has itself as a value, also through others, rests on the assumption that it
// is yes. So a no holds at once, and a yes only when no assumption is open any more, as in
// the search for strongly connected components (Tarjan, 1972).
type variableAnswers struct {
	known map[*shimast.Symbol]bool
	// assumed is, for each variable without a final answer, the place in open of the first
	// one that its answer rests on.
	assumed map[*shimast.Symbol]int
	// open are the variables without a final answer, in the order of the questions.
	open []*shimast.Symbol
	// first is the lowest place in open on which the answer in work rests.
	first int
}

func newVariableAnswers() *variableAnswers {
	return &variableAnswers{
		known: map[*shimast.Symbol]bool{}, assumed: map[*shimast.Symbol]int{}, open: nil, first: noAssumption,
	}
}

// noAssumption is behind every place of an open question.
const noAssumption = math.MaxInt

// answer returns the kept answer for a variable, or asks decide for it once.
func (answers *variableAnswers) answer(symbol *shimast.Symbol, decide func() bool) bool {
	if known, isKnown := answers.known[symbol]; isKnown {
		return known
	}

	if place, isAssumed := answers.assumed[symbol]; isAssumed {
		answers.first = min(answers.first, place)

		return true
	}

	place, around := len(answers.open), answers.first
	answers.assumed[symbol], answers.first = place, noAssumption
	answers.open = append(answers.open, symbol)

	holds := decide()

	switch {
	case !holds:
		// What rested on this variable is asked again.
		answers.close(place)
		answers.known[symbol] = false
	case answers.first >= place:
		for _, other := range answers.close(place) {
			answers.known[other] = true
		}
	default:
		answers.assumed[symbol] = answers.first
		around = min(around, answers.first)
	}

	answers.first = around

	return holds
}

// close takes the variables from a place on out of the open ones, and returns them.
func (answers *variableAnswers) close(place int) []*shimast.Symbol {
	closed := slices.Clone(answers.open[place:])
	for _, symbol := range closed {
		delete(answers.assumed, symbol)
	}

	answers.open = answers.open[:place]

	return closed
}
