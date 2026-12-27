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
// Only a union needs an answer before the whole value has one. Mostly one member
// fits after the parts that are not recursive are checked (kind: "sum"), and the
// value is checked as that one. Otherwise solve finds the greatest fixed point: a
// member is taken for right until one of its parts fails, and then what asked for
// it goes on with its next member. That is the local algorithm of Liu and Smolka
// (Simple linear-time algorithms for minimal fixed points, 1998) for the opposite
// answer. It is a loop with a list too, and looks at each pair once.
//
// Checks of types that are not recursive end by themselves and remember nothing.

// The shared helpers of recursive types. start checks a value and everything that
// waits, later lets a check wait, mark remembers a helper and an object, fits
// finds the member of a union. The others are what they call, as it was when the
// module loaded.
const (
	sharedHelper = "_"
	startHelper  = "_start"
	laterHelper  = "_later"
	findHelper   = "_find"
	markHelper   = "_mark"
	solveHelper  = "_solve"
	fitsHelper   = "_fits"
	newMapHelper = "_Map"
	mapGetHelper = "_mapGet"
	mapSetHelper = "_mapSet"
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
		", checked)) { " + noViolation + endOfIf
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
func (edits *fileEdits) recursiveUnionBody(current *shape) string {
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

	return start + "return " + edits.prefix + fitsHelper + withVisited +
		"checked, path, location, [" + strings.Join(members, argumentSeparator) + "]) ? \"\" : " +
		edits.fail(current) + ";"
}

// visitHelpersSource generates the shared helpers.
//
// visited holds the entries of each object, linked by next: one for each helper
// that has begun to check it, and one for each check that solve has made. first and
// end are the waiting checks. isTried is true while fits looks which members can
// fit, and solving is the entry that solve is checking. Nothing is marked then, as
// the value can still turn out to be another member.
//
// An entry of solve has failed, or holds as far as it is known. askedBy are the
// entries that rest on it, and members are those that it has not tried yet.
func (edits *fileEdits) visitHelpersSource() string {
	prefix := edits.prefix + sharedHelper

	return strings.NewReplacer("function _", functionKeyword+prefix, "$", prefix).Replace(visitHelpers)
}

const visitHelpers = `function _start(check: any, value: unknown, path: string, location: string): string { ` +
	`const visited: any = { entries: new $Map(), first: undefined, end: undefined, isTried: false, ` +
	`solving: undefined }; ` +
	`let failure = check(value, path, location, visited); ` +
	`while (failure === "" && visited.first !== undefined) { ` +
	`const next = visited.first; visited.first = next.next; ` +
	`failure = next.check(next.value, next.path, location, visited); } return failure; } ` +

	`function _later(visited: any, check: any, value: unknown, path: any): string { ` +
	`const added = { check: check, value: value, path: path, next: undefined }; ` +
	`if (visited.first === undefined) { visited.first = added; } else { visited.end.next = added; } ` +
	`visited.end = added; return ""; } ` +

	`function _find(first: any, check: any): any { let entry = first; ` +
	`while (entry !== undefined && entry.check !== check) { entry = entry.next; } return entry; } ` +

	`function _mark(visited: any, helper: string, checked: any): boolean { ` +
	`const first = $mapGet(visited.entries, checked); ` +
	`if ($find(first, helper) !== undefined) { return true; } ` +
	`if (!visited.isTried && visited.solving === undefined) { ` +
	`$mapSet(visited.entries, checked, { check: helper, next: first }); } return false; } ` +

	`function _fits(visited: any, checked: any, path: any, location: string, members: any): boolean { ` +
	`const first = visited.first; const end = visited.end; const isTried = visited.isTried; ` +
	`let fitting: any = undefined; visited.isTried = true; ` +
	`for (let index = members.length - 1; index >= 0; index--) { visited.first = undefined; ` +
	`if (members[index](checked, undefined, location, visited) === "") { ` +
	`fitting = { check: members[index], next: fitting }; } } ` +
	`visited.first = first; visited.end = end; visited.isTried = isTried; ` +
	`if (isTried || fitting === undefined) { return fitting !== undefined; } ` +
	`if (fitting.next === undefined) { return fitting.check(checked, path, location, visited) === ""; } ` +
	`if (visited.solving !== undefined) { visited.solving.members = fitting; return true; } ` +
	`const holds = $solve(visited, checked, location, fitting); ` +
	`visited.first = first; visited.end = end; visited.solving = undefined; return holds; } ` +

	`function _solve(visited: any, checked: any, location: string, fitting: any): boolean { ` +
	`const whole: any = { value: checked, failed: false, askedBy: undefined, members: fitting.next }; ` +
	`let waiting: any = { entry: whole, check: fitting.check, value: checked, next: undefined }; ` +
	`while (waiting !== undefined && !whole.failed) { ` +
	`const { entry, check, value } = waiting; waiting = waiting.next; if (entry.failed) { continue; } ` +
	`const first = $mapGet(visited.entries, value); let asked = $find(first, check); ` +
	`if (asked === undefined) { ` +
	`asked = { check: check, value: value, failed: false, askedBy: undefined, members: undefined, next: first }; ` +
	`$mapSet(visited.entries, value, asked); visited.first = undefined; visited.solving = asked; ` +
	`asked.failed = check(value, undefined, location, visited) !== ""; ` +
	`if (asked.members !== undefined) { ` +
	`waiting = { entry: asked, check: asked.members.check, value: value, next: waiting }; ` +
	`asked.members = asked.members.next; } else if (!asked.failed) { ` +
	`for (let part = visited.first; part !== undefined; part = part.next) { ` +
	`waiting = { entry: asked, check: part.check, value: part.value, next: waiting }; } } } ` +
	`if (!asked.failed) { asked.askedBy = { entry: entry, next: asked.askedBy }; continue; } ` +
	`let failed: any = { entry: entry, next: undefined }; ` +
	`while (failed !== undefined) { const current = failed.entry; failed = failed.next; ` +
	`if (current.failed) { continue; } ` +
	`if (current.members !== undefined) { ` +
	`waiting = { entry: current, check: current.members.check, value: current.value, next: waiting }; ` +
	`current.members = current.members.next; continue; } ` +
	`current.failed = true; ` +
	`for (let asking = current.askedBy; asking !== undefined; asking = asking.next) { ` +
	`failed = { entry: asking.entry, next: failed }; } } } ` +
	`return !whole.failed; } `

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
