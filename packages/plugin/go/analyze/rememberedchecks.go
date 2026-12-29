package analyze

import (
	"iter"
	"maps"
	"slices"
	"strconv"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// The helpers of the check of a type that contains itself. entered begins with a value and
// answers at once when the check has met it before, and left ends with it. The memory is a
// variable of the module, because an argument for it would make every call of the check
// larger, and a deep value would fill the stack earlier.
const (
	enteredHelper = "_entered"
	leftHelper    = "_left"
	memoryName    = "_memory"
)

// rememberedChecks are the shapes whose helpers remember the values that they have met.
//
// The check of a type that contains itself goes down along the value. Without a memory it
// takes every way to a part: 2 ** 60 ways through 60 objects that hold the next one twice, and
// endless ones through a circle. So it asks about each value once. A value that it meets again
// while it is checked counts as right, and when it turns out to be wrong, everything that was
// found right since then is taken back. This is the algorithm for recursive types that keeps
// its assumptions from call to call
// (https://homepages.inf.ed.ac.uk/wadler/papers/gapayev/gapayev-et-al-icfp2000.pdf, section 11
// on why it is exponential otherwise). A value that is wrong although another one counted as
// right stays wrong.
type rememberedChecks struct {
	judged    map[*shape]bool
	remembers map[*shape]bool
}

// rememberChecks finds the shapes whose helpers remember: enough of them to stand on every way
// from a shape back to itself. The objects are asked first, because a list between two of them
// needs no memory of its own.
func (edits *fileEdits) rememberChecks() {
	checks := edits.remembered

	for _, name := range slices.Sorted(maps.Keys(edits.helpers)) {
		checks.search(edits.helpers[name], checkedParts, func(together []*shape) {
			checks.rememberLists(checks.rememberObjects(together))
		})
	}
}

// rememberObjects lets the objects among some shapes remember, and gives the other shapes.
func (checks rememberedChecks) rememberObjects(together []*shape) []*shape {
	for _, current := range together {
		if isObjectShape(current) {
			checks.remembers[current] = true
		}
	}

	return slices.DeleteFunc(slices.Clone(together), isObjectShape)
}

func isObjectShape(current *shape) bool { return current.kind == shapeObject }

// rememberLists lets the shapes that contain themselves without an object between remember.
func (checks rememberedChecks) rememberLists(rest []*shape) {
	inner := rememberedChecks{judged: map[*shape]bool{}, remembers: checks.remembers}

	for _, start := range rest {
		inner.search(start, partsAmong(rest), func(together []*shape) {
			for _, current := range together {
				checks.remembers[current] = true
			}
		})
	}
}

// partsAmong gives the checkedParts of a shape that are among some shapes.
func partsAmong(shapes []*shape) func(current *shape) iter.Seq[*shape] {
	return func(current *shape) iter.Seq[*shape] {
		parts := slices.DeleteFunc(slices.Collect(checkedParts(current)), func(part *shape) bool {
			return !slices.Contains(shapes, part)
		})

		return slices.Values(parts)
	}
}

// search gives the shapes that contain one another to found.
func (checks rememberedChecks) search(
	start *shape, parts func(current *shape) iter.Seq[*shape], found func(together []*shape),
) {
	isJudged := func(current *shape) bool { return checks.judged[current] }
	if isJudged(start) {
		return
	}

	searchComponents(start, parts, isJudged, func(together []*shape) {
		for _, current := range together {
			checks.judged[current] = true
		}

		first := together[settings.FirstElement]
		if len(together) > singleMember || slices.Contains(slices.Collect(parts(first)), first) {
			found(together)
		}
	})
}

// checkedParts are the shapes whose helpers the helper of a shape calls.
func checkedParts(current *shape) iter.Seq[*shape] {
	parts := slices.Clone(current.members)
	for _, member := range current.fields {
		parts = append(parts, member.shape)
	}

	return slices.Values(parts)
}

// enters answers at once about a value that the check has met before.
func (edits *fileEdits) enters(current *shape) string {
	if !edits.remembered.remembers[current] {
		return ""
	}

	edits.remembersParts = true

	return "const met = " + edits.prefix + enteredHelper + settings.OpenParenthesis +
		javaScriptString(edits.names[current]) + ", checked); if (typeof met === \"string\") { return met; } "
}

// leaves renders the answer about a value that enters has begun with.
func (edits *fileEdits) leaves(current *shape, failure string) string {
	if !edits.remembered.remembers[current] {
		return failure
	}

	return edits.prefix + leftHelper + "(met, " + failure + settings.CloseParenthesis
}

// memorySource generates the helpers of the memory. The check of a small value costs less
// without one, so the memory begins only when the value turns out to be deep or to have many
// parts; what the check has begun with before counts for nothing. values has false for a value
// that counts as right, true when something rests on this, and the violation for a wrong one.
// trail has the right ones in the order in which the check met them. Where nothing rests on a
// wrong value, the others stay, so a value without a circle is never checked twice.
func (edits *fileEdits) memorySource() string {
	if !edits.remembersParts {
		return ""
	}

	memory, newMap := edits.prefix+memoryName, "new "+edits.prefix+visitedHelper+"<any, any>()"

	return functionKeyword + edits.prefix + enteredHelper + "(kind: string, value: any): any { " +
		"const memory = " + memory + "; memory.depth++; memory.steps++; " +
		"if (memory.kinds === null) { if (memory.depth < " + strconv.Itoa(settings.CheckDepthWithoutMemory) +
		" && memory.steps < " + strconv.Itoa(settings.CheckStepsWithoutMemory) + ") { return -1; } " +
		"memory.kinds = " + newMap + "; } " +
		"let values = memory.kinds.get(kind); " +
		"if (values === " + edits.missing() + ") { values = " + newMap + "; memory.kinds.set(kind, values); } " +
		"const known = values.get(value); " +
		"if (known !== " + edits.missing() + ") { memory.depth--; if (typeof known === \"string\") { return known; } " +
		"if (!known) { values.set(value, true); } return \"\"; } " +
		"values.set(value, false); return memory.trail.push(values, value) - 2; } " +
		functionKeyword + edits.prefix + leftHelper + "(met: number, failure: string): string { " +
		"const memory = " + memory + "; memory.depth--; if (failure === \"\" || met < 0) { return failure; } " +
		"const trail = memory.trail; " +
		"if (trail[met].get(trail[met + 1])) { for (let index = met + 2; index < trail.length; index += 2) { " +
		"if (typeof trail[index].get(trail[index + 1]) !== \"string\") { trail[index].delete(trail[index + 1]); } } " +
		"trail.length = met + 2; } trail[met].set(trail[met + 1], failure); return failure; } "
}

// withMemory renders the call of a check with a memory of its own: a getter that the check
// reads can start another check.
func (edits *fileEdits) withMemory(call string) string {
	if !edits.remembersParts {
		return "const failure = " + call + statementEnd
	}

	memory := edits.prefix + memoryName

	return "const before = " + memory + "; let failure: string; " +
		memory + " = { depth: 0, steps: 0, kinds: null, trail: [] }; " +
		"try { failure = " + call + "; } finally { " + memory + " = before; } "
}

// captureForMemory declares what the memory needs when the module loads.
func (edits *fileEdits) captureForMemory() {
	if edits.remembersParts {
		edits.insert(edits.firstStatementPosition(), "let "+edits.prefix+memoryName+": any = null; ")
	}
}
