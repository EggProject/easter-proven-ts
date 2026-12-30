package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
)

// movedPlace is where the patterns of a declaration read their values, and the texts
// around them there.
type movedPlace struct {
	// start stands in front of the first pattern, and end behind the last one.
	start, end string
	position   int
	// isParameter says that each pattern stands in the pattern of a last parameter, which
	// gives it no value of its own.
	isParameter bool
	// isInner says that the patterns are the parameters of a function around the body.
	isInner bool
}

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
		before = argumentSeparator
	}

	if place.isInner {
		edits.closeAt(declaration.Body(), "))()")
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
			position: declaration.End(), start: argumentSeparator, end: "", isParameter: false, isInner: false,
		}
	case movesIntoBody(declaration):
		return edits.placeInBody(declaration.Body())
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
		end: endStatement, isParameter: false, isInner: false,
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
func (edits *fileEdits) placeInBody(body *shimast.Node) movedPlace {
	if body.Kind == shimast.KindBlock {
		return movedPlace{
			position: edits.startOf(body) + len("{"), start: " var ", end: ";", isParameter: false, isInner: false,
		}
	}

	return movedPlace{
		position: edits.startOf(body), start: valueStart, end: ") => (", isParameter: false, isInner: true,
	}
}

// placeInParameters is a last parameter that no call can give: the patterns stand in it
// with their values as defaults, and the length of the function stays the same.
func placeInParameters(function *shimast.Node) movedPlace {
	parameters := function.ParameterList()
	place := movedPlace{
		position: parameters.Nodes[len(parameters.Nodes)-singleArgument].End(), start: ", ...{ ",
		end: blockEnd + anyAnnotation, isParameter: true, isInner: false,
	}

	if parameters.HasTrailingComma() {
		place.position, place.start = parameters.End(), " ...{ "
	}

	return place
}
