package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// movedPlace is where the patterns of a declaration read their values, and the texts
// around them there.
type movedPlace struct {
	// start stands in front of the first pattern, and end behind the last one.
	start, end string
	position   int
	// order puts the patterns in front of the checks of the parameters, which read the names that the
	// patterns declare.
	order int
	// isParameter says that each pattern stands in the pattern of a last parameter, which
	// gives it no value of its own.
	isParameter bool
	// isInner says that the patterns are the parameters of a function around the body.
	isInner bool
}

// startsBody puts the patterns of the parameters in front of every check at the start of a body, also of
// those that insertFirst puts there.
const startsBody = -2

// movePatterns gives the values of some patterns a name, and lets the patterns read them
// behind the declaration. A pattern stands in front of those inside of it, because it declares
// the names that these read.
func (analyzer *Analyzer) movePatterns(edits *fileEdits, declaration *shimast.Node, patterns []*shimast.Node) {
	slices.SortFunc(patterns, func(first, second *shimast.Node) int { return first.Pos() - second.Pos() })

	place := edits.placeBehind(declaration)
	before := place.start

	for index, pattern := range patterns {
		name := edits.stateName()
		edits.replace(pattern, name)

		if place.isParameter {
			before += javaScriptString(name) + ": "
		}

		behind := place.textBehind(analyzer.countedName(edits, name, analyzer.guards.steps[pattern]))
		if index == len(patterns)-singleArgument {
			behind += place.end
		}

		edits.insertMoved(place.position, before, pattern, behind)
		edits.edits[len(edits.edits)-singleMember].start = place.order

		before = argumentSeparator
	}

	if place.isInner {
		edits.closeLast(declaration.Body(), "))()")
	}
}

// textBehind is the text behind a moved pattern, which gives it the value.
func (place *movedPlace) textBehind(value string) string {
	if place.isParameter {
		return assignment + value
	}

	return anyAnnotation + assignment + value
}

// placeBehind is where patterns stand behind their declaration: as further variables, or
// in one of the places of the functions below.
func (edits *fileEdits) placeBehind(declaration *shimast.Node) movedPlace {
	switch {
	case declaration.Kind == shimast.KindForOfStatement:
		return edits.placeInLoop(declaration)
	case !shimast.IsFunctionLike(declaration):
		return movedPlace{
			position: declaration.End(), start: argumentSeparator, end: "",
			isParameter: false, order: settings.Zero, isInner: false,
		}
	case movesIntoBody(declaration):
		return edits.placeInBody(declaration)
	default:
		return placeInParameters(declaration)
	}
}

// placeInLoop is the start of the body of a for...of statement.
func (edits *fileEdits) placeInLoop(loop *shimast.Node) movedPlace {
	body := loop.Statement()

	edits.closeAt(body, blockEnd)

	return movedPlace{
		position: edits.startOf(body), start: "{ " + keywordOf(loop.AsForInOrOfStatement().Initializer),
		end: endStatement, isParameter: false, order: settings.Zero, isInner: false,
	}
}

// keywordOf is the keyword of a declaration, with the space behind it. A pattern cannot stand
// in a declaration with using.
func keywordOf(list *shimast.Node) string {
	switch {
	case list.Flags&shimast.NodeFlagsConst != noFlags:
		return "const "
	case list.Flags&shimast.NodeFlagsLet != noFlags:
		return "let "
	default:
		return "var "
	}
}

// placeInBody is the start of the body of a function. An expression gets a function around
// it, whose parameters are the patterns.
func (edits *fileEdits) placeInBody(function *shimast.Node) movedPlace {
	body := function.Body()
	if body.Kind == shimast.KindBlock {
		position := edits.startOf(body) + len("{")
		// A directive counts only in front of every other statement.
		if last := statementBeforeChecks(function); last != nil && isDirective(last) {
			position = last.End()
		}

		return movedPlace{
			position: position, start: " var ", end: ";", isParameter: false, order: startsBody, isInner: false,
		}
	}

	return movedPlace{
		position: edits.startOf(body), start: valueStart, end: ") => (",
		isParameter: false, order: startsBody, isInner: true,
	}
}

// placeInParameters is a last parameter that no call can give: the patterns stand in it
// with their values as defaults, and the length of the function stays the same.
func placeInParameters(function *shimast.Node) movedPlace {
	parameters := function.ParameterList()
	place := movedPlace{
		position: parameters.Nodes[len(parameters.Nodes)-singleArgument].End(), start: ", ...{ ",
		end: blockEnd + anyAnnotation, isParameter: true, order: startsBody, isInner: false,
	}

	if parameters.HasTrailingComma() {
		place.position, place.start = parameters.End(), " ...{ "
	}

	return place
}
