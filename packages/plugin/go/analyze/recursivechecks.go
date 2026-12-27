package analyze

import (
	"slices"
	"strings"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// The checks of recursive types. An object can point back to itself
// (child.parent), be reached on several ways, and be tried for several members of
// a union, and a list can be longer than the stack is deep. So the check of a
// recursive part is no call: it waits in a list, and each pair of a helper and an
// object is checked once. An object whose check has begun counts as correct: it
// is, unless one of the waiting checks fails, and then the whole value fails.
//
// Only a union asks for an answer before it goes on. Mostly one member fits after
// the parts that are not recursive are checked (kind: "sum"), and the value is
// checked as that one. Otherwise each member is tried to its end, and what was
// found correct on the way is taken back when the member does not fit. What rests
// on nothing outside of the union stays, so that it is not checked again.
// When two members fit alike and contain the union themselves, each part is tried
// inside the trial of the one before, so there a list of about twenty thousand
// parts overflows the stack.
//
// Checks of types that are not recursive end by themselves and remember nothing.

// The shared helpers of recursive types. start checks a value and everything that
// waits, later lets a check wait, mark remembers a helper and an object, fits
// finds the member of a union. The others are what they call, as it was when the
// module loaded.
const (
	sharedHelper   = "_"
	startHelper    = "_start"
	completeHelper = "_complete"
	laterHelper    = "_later"
	markHelper     = "_mark"
	undoHelper     = "_undo"
	fitsHelper     = "_fits"
	newMapHelper   = "_Map"
	mapGetHelper   = "_mapGet"
	mapSetHelper   = "_mapSet"
	// partsPrefix begins the name of the check that lets recursive parts wait.
	partsPrefix = "_partsOf"
	// withVisited begins the arguments of a helper that remembers.
	withVisited = "(visited, "
	// endOfIf ends a block that returns.
	endOfIf = " } "
)

// recursion tells how the parts of a shape lead back to it.
type recursion struct {
	// onCycle marks a shape that is a part of itself.
	onCycle bool
	// reachesCycle marks a shape with such a part, or that is one.
	reachesCycle bool
}

// recursionSearch finds the shapes that are parts of themselves: the strongly
// connected components of the shapes and their parts, by the algorithm of Tarjan.
type recursionSearch struct {
	numbers map[*shape]int
	stack   []*shape
}

// recursionOf tells whether a shape is recursive.
func (edits *fileEdits) recursionOf(current *shape) recursion {
	if known, found := edits.recursions[current]; found {
		return known
	}

	search := recursionSearch{numbers: map[*shape]int{}, stack: nil}
	edits.findRecursion(&search, current)

	return edits.recursions[current]
}

// findRecursion returns the smallest number of a shape that current leads to and
// that leads to current.
func (edits *fileEdits) findRecursion(search *recursionSearch, current *shape) int {
	number := len(search.numbers)
	lowest := number
	search.numbers[current] = number
	search.stack = append(search.stack, current)

	parts := edits.checkedParts(current)
	for _, part := range parts {
		lowest = min(lowest, edits.lowestOf(search, part, number))
	}

	if lowest == number {
		edits.endComponent(search, current, parts)
	}

	return lowest
}

// lowestOf is the number that a part leads back to, or number when it leads to
// no shape whose search has not ended.
func (edits *fileEdits) lowestOf(search *recursionSearch, part *shape, number int) int {
	if _, isKnown := edits.recursions[part]; isKnown {
		return number
	}

	if visited, isVisited := search.numbers[part]; isVisited {
		return visited
	}

	return edits.findRecursion(search, part)
}

// endComponent takes the shapes that lead to one another from the stack. The
// parts of the first one are known, or are among them.
func (edits *fileEdits) endComponent(search *recursionSearch, first *shape, parts []*shape) {
	start := slices.Index(search.stack, first)
	component := search.stack[start:]
	search.stack = search.stack[:start]

	onCycle := len(component) > singleMember || slices.Contains(parts, first)
	found := recursion{
		onCycle: onCycle,
		reachesCycle: onCycle || slices.ContainsFunc(parts, func(part *shape) bool {
			return edits.recursions[part].reachesCycle
		}),
	}

	for _, member := range component {
		edits.recursions[member] = found
	}
}

// checkedParts are the parts of a shape that its check looks at.
func (edits *fileEdits) checkedParts(current *shape) []*shape {
	return slices.DeleteFunc(partsOf(current), func(part *shape) bool { return edits.checkerName(part) == "" })
}

// recursiveHelperSource generates the two helpers of a type with a recursive
// part: the one that others call, and the one that lets the recursive parts wait.
func (edits *fileEdits) recursiveHelperSource(name string, current *shape) string {
	edits.visits = true

	return functionKeyword + edits.prefix + name + "(value: unknown, path: string, location: string): string { " +
		"return " + edits.prefix + startHelper + settings.OpenParenthesis + edits.prefix + partsPrefix + name +
		", value, path, location); } " +
		functionKeyword + edits.prefix + partsPrefix + name +
		"(value: unknown, path: string, location: string, visited: any): string { " +
		"const checked: any = value; " + edits.shapeCheckBody(name, current) + " } "
}

// laterPart renders a check that waits.
func (edits *fileEdits) laterPart(name, valueText, pathText string) string {
	return edits.prefix + laterHelper + withVisited + edits.prefix + partsPrefix + name + argumentSeparator +
		valueText + argumentSeparator + pathText + settings.CloseParenthesis
}

// pathTo renders the path of a part. A recursive type is checked without a path
// where only the answer counts.
func (edits *fileEdits) pathTo(current *shape, partText string) string {
	if edits.recursionOf(current).reachesCycle {
		return "path && path + " + partText
	}

	return "path + " + partText
}

// probedFailure is the violation where only the answer counts.
func (edits *fileEdits) probedFailure() string {
	if !edits.visits {
		return ""
	}

	return "if (path === undefined) { return label; } "
}

// markOnCycle generates the end of the check of an object whose check has begun.
func (edits *fileEdits) markOnCycle(name string, current *shape) string {
	if !edits.recursionOf(current).onCycle {
		return ""
	}

	return "if (" + edits.prefix + markHelper + withVisited + javaScriptString(name) +
		", checked) !== undefined) { " + noViolation + endOfIf
}

// waitingLast puts the checks that wait behind the others.
func (edits *fileEdits) waitingLast(checks []string) []string {
	later := edits.prefix + laterHelper
	isLater := func(check string) bool { return strings.Contains(check, later) }

	return append(
		slices.DeleteFunc(slices.Clone(checks), isLater),
		slices.DeleteFunc(slices.Clone(checks), func(check string) bool { return !isLater(check) })...)
}

// recursiveUnionBody generates the check of a union with a recursive member. The
// members that are not recursive are asked first.
func (edits *fileEdits) recursiveUnionBody(name string, current *shape) string {
	var plain, recursive []*shape

	for _, member := range current.members {
		if edits.recursionOf(member).reachesCycle {
			recursive = append(recursive, member)
		} else {
			plain = append(plain, member)
		}
	}

	accepted := edits.acceptedMembers(plain)
	members := make([]string, settings.EmptyLength, len(recursive))

	for _, member := range recursive {
		members = append(members, edits.prefix+partsPrefix+edits.checkerName(member))
	}

	start := ""
	if len(accepted) > settings.EmptyLength {
		start = "if (" + strings.Join(accepted, orElse) + ") { " + noViolation + endOfIf
	}

	return start + "return " + edits.prefix + fitsHelper + withVisited + javaScriptString(name) +
		", checked, path, location, [" + strings.Join(members, argumentSeparator) + "]) ? \"\" : " +
		edits.fail(current) + ";"
}

// visitHelpersSource generates the shared helpers.
//
// visited holds the entries of each object, one for each helper, linked by next.
// holds is true for one that counts as correct, false for a union that does not
// fit, and undefined for one that was taken back. Those that rest on a check that
// has not ended are linked from the last to the first by before, each with its
// position there; the position of any other is -1. lowest is the lowest position
// that the running trial rests on. first and end are the waiting checks.
func (edits *fileEdits) visitHelpersSource() string {
	prefix := edits.prefix + sharedHelper

	return strings.NewReplacer("function _", functionKeyword+prefix, "$", prefix).Replace(visitHelpers)
}

const visitHelpers = `function _start(check: any, value: unknown, path: string, location: string): string { ` +
	`return $complete({ entries: new $Map(), last: undefined, size: 0, lowest: 0, ` +
	`first: undefined, end: undefined }, ` +
	`check, value, path, location); } ` +

	`function _complete(visited: any, check: any, value: unknown, path: any, location: string): string { ` +
	`let failure = check(value, path, location, visited); ` +
	`while (failure === "" && visited.first !== undefined) { ` +
	`const next = visited.first; visited.first = next.next; ` +
	`failure = next.check(next.value, next.path, location, visited); } return failure; } ` +

	`function _later(visited: any, check: any, value: unknown, path: any): string { ` +
	`const added = { check: check, value: value, path: path, next: undefined }; ` +
	`if (visited.first === undefined) { visited.first = added; } else { visited.end.next = added; } ` +
	`visited.end = added; return ""; } ` +

	`function _mark(visited: any, helper: string, checked: any): any { ` +
	`const first = $mapGet(visited.entries, checked); let entry = first; ` +
	`while (entry !== undefined && entry.helper !== helper) { entry = entry.next; } ` +
	`if (entry === undefined) { ` +
	`entry = { helper: helper, holds: undefined, position: -1, before: undefined, next: first }; ` +
	`$mapSet(visited.entries, checked, entry); } ` +
	`if (entry.holds !== undefined) { ` +
	`if (entry.position >= 0 && entry.position < visited.lowest) { visited.lowest = entry.position; } ` +
	`return entry.holds; } ` +
	`entry.holds = true; entry.position = visited.size; entry.before = visited.last; ` +
	`visited.last = entry; visited.size++; return undefined; } ` +

	`function _undo(visited: any, last: any, size: number): void { ` +
	`for (let entry = visited.last; entry !== last; entry = entry.before) { ` +
	`entry.holds = undefined; entry.position = -1; } ` +
	`visited.last = last; visited.size = size; } ` +

	`function _fits(visited: any, helper: string, checked: any, path: any, location: string, ` +
	`members: any): boolean { ` +
	`const first = visited.first; const end = visited.end; const lowest = visited.lowest; ` +
	`const last = visited.last; const size = visited.size; let fitting = 0; let only = 0; ` +
	`for (let index = 0; index < members.length; index++) { visited.first = undefined; ` +
	`if (members[index](checked, undefined, location, visited) === "") { fitting++; only = index; } ` +
	`$undo(visited, last, size); } ` +
	`visited.first = first; visited.end = end; visited.lowest = lowest; ` +
	`if (fitting < 2) { return fitting === 1 && members[only](checked, path, location, visited) === ""; } ` +
	`const known = $mark(visited, helper, checked); if (known !== undefined) { return known; } ` +
	`const entry = visited.last; let holds = false; ` +
	`for (let index = 0; !holds && index < members.length; index++) { ` +
	`visited.first = undefined; visited.lowest = visited.size; ` +
	`holds = $complete(visited, members[index], checked, undefined, location) === ""; ` +
	`if (!holds) { $undo(visited, entry, size + 1); } } ` +
	`visited.first = first; visited.end = end; ` +
	`if (holds && visited.lowest < size) { ` +
	`if (lowest < visited.lowest) { visited.lowest = lowest; } return true; } ` +
	`for (let settled = visited.last; settled !== last; settled = settled.before) { settled.position = -1; } ` +
	`entry.holds = holds; visited.last = last; visited.size = size; visited.lowest = lowest; return holds; } `

// visitCaptures are the statements that keep the methods of Map as they were when
// the module loaded, so that one replaced later cannot weaken the checks.
func (edits *fileEdits) visitCaptures() string {
	if !edits.visits {
		return ""
	}

	const (
		call = " = " + globalObject + "Function.prototype.call.bind(" + globalObject
		get  = "const $Map = " + globalObject + "Map; const $mapGet: any" + call + "Map.prototype.get); "
	)

	return strings.ReplaceAll(get+"const $mapSet: any"+call+"Map.prototype.set); ", "$", edits.prefix+sharedHelper)
}
