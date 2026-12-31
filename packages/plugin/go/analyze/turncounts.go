package analyze

import (
	"maps"
	"slices"
	"strconv"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// A page calls the callback of a MutationObserver, and the listeners of slotchange, in a microtask: when the
// code that runs has ended, and before the page does anything else
// (https://dom.spec.whatwg.org/#queue-a-mutation-observer-compound-microtask). A callback that changes what
// it observes is called again in the same way, and the page stands still for ever.
//
// Which nodes an observer sees only the run knows, and many correct callbacks change another part of the
// page. So the emitted code counts these calls until the page gets to its next task.
const (
	slotEvent   = "slotchange"
	turnHelper  = "_turn"
	turnsNote   = "_turns"
	notedTurn   = "_turned"
	turnsReason = "it changes the page again each time that the page calls it for such a change"
)

// observe notes the callback that a new MutationObserver gets.
func (flow *programFlow) observe(run *libraryRun) {
	if listedName(run.name) != "MutationObserver.new" {
		return
	}

	for _, argument := range run.call.arguments {
		flow.countTurns(argument)
	}
}

// countTurns notes the functions of the project in a cell, and those of an object with handleEvent.
func (flow *programFlow) countTurns(callbacks *valueCell) {
	flow.each(callbacks, func(held *entity) {
		flow.countTurn(held)

		if held.kind == objectEntity {
			flow.each(flow.hiddenMember(held, "handleEvent").values, flow.countTurn)
		}
	})
}

func (flow *programFlow) countTurn(held *entity) {
	if held.kind == functionEntity {
		flow.graph.turning[held.node] = true
	}
}

// writeTurns writes the count into each function that a page calls in this way. It stands in the function
// and not around it, so that removeEventListener finds the same one.
func (found *structures) writeTurns(byFile map[*shimast.SourceFile]*fileEdits) {
	if found.analyzer.recursion == nil {
		return
	}

	for _, function := range found.inOrder(slices.Collect(maps.Keys(found.analyzer.recursion.graph.turning))) {
		edits := byFile[sourceFileOf(function)]
		if edits == nil || !isCode(function) || function.Body() == nil {
			continue
		}

		edits.countsTurns = true
		counted := edits.prefix + turnHelper + settings.OpenParenthesis +
			javaScriptString("the changes of the page") + argumentSeparator +
			javaScriptString(found.analyzer.location(edits.file, function)) + settings.CloseParenthesis

		if body := function.Body(); body.Kind == shimast.KindBlock {
			edits.insertFirst(entryPosition(function), entryStatements(function, counted))
		} else {
			edits.insertFirst(edits.startOf(body), settings.OpenParenthesis+counted+argumentSeparator+
				settings.OpenParenthesis)
			edits.closeLast(body, settings.CloseParenthesis+settings.CloseParenthesis)
		}
	}
}

// turnsSource is the helper that counts these calls. A timer runs in a task of its own, so it sets the count
// back as soon as the page goes on. Calls that one piece of code makes one after the other, such as those
// of dispatchEvent in a loop, are one turn: the note of a turn goes in the next microtask, which runs before
// the page calls a callback for a change that this turn makes.
func (edits *fileEdits) turnsSource() string {
	turns, noted := edits.prefix+turnsNote, edits.prefix+notedTurn

	return "var " + turns + " = 0; var " + noted + " = false; " +
		functionKeyword + edits.prefix + turnHelper + "(" + violationPlace + "): void { " +
		"if (" + noted + ") { return; } const page = globalThis as any; " +
		"if (" + turns + " === 0) { page.setTimeout(() => { " + turns + " = 0; }); } " +
		noted + " = true; page.queueMicrotask(() => { " + noted + " = false; }); " +
		"if (++" + turns + " > " + strconv.Itoa(settings.PageTurnLimit) + ") { " + edits.prefix + grewHelper +
		"(name, location, " + javaScriptString(turnsReason) + "); } } "
}
