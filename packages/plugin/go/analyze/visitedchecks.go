package analyze

import (
	"strconv"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

const (
	growsOutside = "the walk goes on, although it has visited every value that was there"
	notReset     = "-1"
)

// writeVisitedCheck counts the values that a loop visits, and the rounds since the last new one: a walk
// takes at most every element that its list had then. Only code outside of the program can make it take
// more, because the program adds none without a new value.
func (found *structures) writeVisitedCheck(edits *fileEdits, loop *shimast.Node, visited *visitedLoop) {
	first := visited.additions[settings.FirstElement].insertion.kept
	rounds, limit := edits.stateName(), strconv.Itoa(settings.StructureSizeLimit)
	edits.countsWalks = true

	stop := edits.prefix + grewHelper + settings.OpenParenthesis +
		javaScriptString(nodeText(sourceFileOf(first), first)) + argumentSeparator +
		javaScriptString(found.analyzer.location(edits.file, loop)) + argumentSeparator +
		javaScriptString(growsOutside) + ");"
	stopWithout := func(count string) string { return "if (--" + count + " < 0) { " + stop + " } " }
	check := stopWithout(rounds)

	if visited.isCounted {
		values := edits.stateName()
		edits.wrapLoop(loop, rounds+assignment+notReset+argumentSeparator+values+assignment+limit)

		first := rounds + assignment + found.roundsLeft(loop, visited.list) + statementEnd
		check = "if (" + rounds + " < 0) { " + first + "} else " + check

		for _, addition := range visited.additions {
			writeAddition(edits, addition, stopWithout(values)+rounds+assignment+notReset+statementEnd)
		}
	} else {
		edits.wrapLoop(loop, rounds+assignment+limit)
	}

	if body := loop.Statement(); body.Kind == shimast.KindBlock {
		edits.insert(edits.startOf(body)+len("{"), " "+check)
	} else {
		edits.wrap(body, "{ "+check, blockEnd)
	}
}

// writeAddition notes a new value in front of the statement that puts it into the Set.
func writeAddition(edits *fileEdits, addition visitedAddition, note string) {
	inserted := addition.insertion
	if !addition.isNew {
		asked := nodeText(edits.file, inserted.kept) + ".has(" + nodeText(edits.file, inserted.value) + ")"
		note = "if (!" + asked + ") { " + note + "} "
	}

	statement := withOuter(inserted.call).Parent
	if statement.Parent.Kind == shimast.KindBlock {
		edits.insert(edits.startOf(statement), note)
	} else {
		edits.wrap(statement, "{ "+note, blockEnd)
	}
}

// roundsLeft is how many rounds a loop can have before it needs a new value.
func (*structures) roundsLeft(loop, list *shimast.Node) string {
	switch {
	case list == nil:
		return strconv.Itoa(singleMember)
	case list.Kind != shimast.KindIdentifier || loop.Statement().Locals() != nil &&
		loop.Statement().Locals().Get(list.Text()) != nil:
		return strconv.Itoa(settings.StructureSizeLimit)
	default:
		return list.Text() + "." + lengthProperty
	}
}
