package analyze

import (
	"slices"
	"strconv"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// The helpers that count the calls of a walk along the nodes of a page. levels gives a function how many
// calls may follow: what the call around it has left, or the number of the nodes when the walk starts.
// deeper notes what the next call has left, and deeperEach does so for each call of a callback.
const (
	levelsHelper     = "_levels"
	deeperHelper     = "_deeper"
	deeperEachHelper = "_deeperEach"
	leftNote         = "_left"
)

// canCount reports whether the emitted code can count the calls of a walk: each function has one parameter
// with a node, and each call hands the count on.
func (found *structures) canCount(walk *pageWalk) bool {
	for _, arc := range walk.arcs {
		if !walk.measures(arc.from) || !walk.measures(arc.into) {
			return false
		}
	}

	return all(walk.runs, func(run graphRun) bool {
		return walk.stepOf(run) != nil && canStartWithCount(run.code) &&
			sourceFileOf(run.site) == sourceFileOf(run.code) && found.canNote(run)
	})
}

// measures notes the parameter with the node of a function, and reports whether it is the only one.
func (walk *pageWalk) measures(parameter *shimast.Node) bool {
	code := codeWith(parameter)
	if walk.measured[code] == nil {
		walk.measured[code] = parameter
	}

	return walk.measured[code] == parameter
}

// stepOf is the step that a call makes, or nil.
func (walk *pageWalk) stepOf(run graphRun) *partArc {
	index := slices.IndexFunc(walk.arcs, func(arc partArc) bool { return arc.run == run })
	if index < settings.FirstElement {
		return nil
	}

	return &walk.arcs[index]
}

// canStartWithCount reports whether no code runs between the call of a function and its body.
func canStartWithCount(function *shimast.Node) bool {
	return isCode(function) && !isClass(function) && function.Body() != nil &&
		all(function.Parameters(), isPlainParameter)
}

// canNote reports whether the count can be handed on at a call, and only the function of the walk takes it.
func (found *structures) canNote(run graphRun) bool {
	if run.site.Kind != shimast.KindCallExpression || slices.ContainsFunc(run.site.Arguments(), isSpread) ||
		len(run.site.Arguments()) == settings.EmptyLength || makesGenerator(run.code) && !isReadAtOnce(run.site) ||
		makesGenerator(run.code) && !run.direct {
		return false
	}

	return all(found.edges.runsAt(run.site), func(other graphRun) bool { return other.code == run.code })
}

// writePageWalks writes the checks of the walks along the nodes of a page.
func (found *structures) writePageWalks(byFile map[*shimast.SourceFile]*fileEdits) {
	for _, walk := range found.pageWalks {
		states := map[*shimast.Node]string{}

		for _, run := range walk.runs {
			edits := byFile[sourceFileOf(run.site)]
			edits.countsLevels = true

			if states[run.from] == "" {
				states[run.from] = edits.stateName()
				walk.writeLevels(edits, run.from, states[run.from])
			}

			found.writeStep(edits, walk.stepOf(run), states[run.from])
		}
	}
}

// writeLevels writes what a function does first: it takes the count.
func (walk *pageWalk) writeLevels(edits *fileEdits, function *shimast.Node, state string) {
	text := "const " + state + assignment + edits.prefix + levelsHelper + settings.OpenParenthesis +
		walk.measured[function].Name().Text() + argumentSeparator + strconv.Itoa(int(walk.start)) +
		settings.CloseParenthesis

	body := function.Body()
	if body.Kind == shimast.KindBlock {
		edits.insertFirst(entryPosition(function), entryStatements(function, text))

		return
	}

	edits.insertFirst(edits.startOf(body), "{ "+text+"; return (")
	edits.closeLast(body, "); }")
}

// writeStep hands the count on at a call. The body of a generator starts when its reader asks for the
// first value, so the note stands behind its call and not in front of it.
func (found *structures) writeStep(edits *fileEdits, step *partArc, state string) {
	run := step.run
	noted, helper := run.site.Arguments()[len(run.site.Arguments())-singleArgument], deeperHelper

	if !run.direct {
		noted, helper = found.callbackAt(run).callback, deeperEachHelper
	} else if makesGenerator(run.code) {
		noted = run.site
	}

	left := state
	if step.isLower {
		left += " - 1"
	}

	parameter := nodeText(edits.file, step.from.Name())
	edits.wrap(noted, edits.prefix+helper+settings.OpenParenthesis+left+argumentSeparator+
		javaScriptString(parameter)+argumentSeparator+
		javaScriptString(found.analyzer.location(edits.file, run.site))+argumentSeparator, settings.CloseParenthesis)
}

// levelsSource are the helpers that count the calls of a walk. A walker counts the nodes, because an
// element of a form can hide a member such as firstChild behind its name
// (https://html.spec.whatwg.org/multipage/forms.html#the-form-element). A text that a call puts into the
// last element is one node more than there were.
func (edits *fileEdits) levelsSource() string {
	note, missing := edits.prefix+leftNote, edits.missing()

	return "var " + note + ": any; " + functionKeyword + edits.prefix + levelsHelper +
		"(node: any, start: number): number { const passed = " + note + "; " + note + assignment + missing + "; " +
		"if (passed !== " + missing + ") { return passed; } if (node === null || node === " + missing +
		") { return 0; } " +
		"const top = start === " + strconv.Itoa(int(startsAtRoot)) + " ? node.getRootNode() : start === " +
		strconv.Itoa(int(startsAtParent)) + " ? node.parentNode ?? node : node; " +
		"const walker = (top.ownerDocument ?? top).createTreeWalker(top); let size = 1; " +
		"while (walker.nextNode() !== null) { size++; } return size; } " +
		functionKeyword + edits.prefix + deeperHelper + "(left: number, " + violationPlace + ", held: any): any { " +
		"if (left < 0) { " + edits.prefix + grewHelper +
		"(name, location, \"the walk goes on for longer than the page had nodes\"); } " + note +
		" = left; return held; } " +
		functionKeyword + edits.prefix + deeperEachHelper + "(left: number, " + violationPlace +
		", callback: any): any { return function (this: any, ...given: any[]): any { " + edits.prefix + deeperHelper +
		"(left, name, location, " + missing + "); return callback.apply(this, given); }; } "
}
