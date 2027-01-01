package analyze

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// violationPlace are the parameters of a helper that name a value and its place.
const violationPlace = "name: string, location: string"

// heldParameter is the value that a helper checks.
const heldParameter = "(held: any, "

// readingParameters are the first parameters of the helpers that read the elements of a
// value.
const readingParameters = "(held: any, read: (held: any) => any, "

// givesMissing gives a missing value back as it is, so that the place which reads it ends
// with the error that it has without the check.
func (edits *fileEdits) givesMissing() string {
	return "if (" + edits.isMissing() + ") { return read(held); } "
}

// isMissing is the condition that a held value is none.
func (edits *fileEdits) isMissing() string {
	return "held === " + edits.missing() + " || held === null"
}

// guardHelpersSource generates the helpers of the checks that keep a loop from being
// endless.
func (edits *fileEdits) guardHelpersSource() string {
	if !edits.stopsLoops() {
		return ""
	}

	var source strings.Builder

	source.WriteString(edits.grewSource())

	for _, helper := range []struct {
		source   func() string
		isNeeded bool
	}{
		{edits.typedSource, edits.checksTypes},
		{edits.placedSource, edits.checksFound},
		{edits.sizeSource, edits.asksSizes()},
		{edits.mappedSource, edits.checksMapped},
		{edits.comparedSource, edits.checksComparisons},
		{edits.targetSource, edits.checksTargets},
		{edits.stepsSource, edits.checksSteps || edits.checksMapped || edits.checksComparisons},
		{edits.elementsSource, edits.copiesSteps},
		{edits.indexedSource, edits.readsIndexes},
		{edits.callbackSource, edits.checksCallbacks},
		{edits.limitSource, edits.checksLimits},
		{edits.mostSource, edits.checksMost},
		{edits.walkSource, edits.checksWalks},
		{edits.levelsSource, edits.countsLevels},
		{edits.turnsSource, edits.countsTurns},
	} {
		if helper.isNeeded {
			source.WriteString(helper.source())
		}
	}

	return source.String()
}

// stopsLoops reports whether a check can stop a loop.
func (edits *fileEdits) stopsLoops() bool {
	return edits.asksSizes() || edits.checksTypes || edits.checksFound || edits.checksLimits ||
		edits.checksPlaces || edits.countsWalks || edits.checksWalks || edits.countsLevels ||
		edits.countsTurns
}

// asksSizes reports whether a check asks for the size of a value.
func (edits *fileEdits) asksSizes() bool {
	return edits.checksSizes || edits.checksCallbacks || edits.checksSteps || edits.copiesSteps ||
		edits.checksMapped || edits.checksComparisons
}

// stops renders the call that stops a loop.
func (edits *fileEdits) stops() string {
	return edits.prefix + grewHelper + "(name, location); "
}

// roundsLimit renders the largest number of elements that a reader may take.
func (edits *fileEdits) roundsLimit() string {
	return "limit === " + edits.missing() + " ? " + edits.prefix + sizeHelper + "(held, name, location) : " +
		"typeof limit === \"number\" ? limit : " + edits.prefix + sizeHelper + "(limit, name, location)"
}

// grewSource is the helper that throws. The error has the name of every violation, so a
// caller finds both alike.
func (edits *fileEdits) grewSource() string {
	return functionKeyword + edits.prefix + grewHelper + "(" + violationPlace +
		", reason = \"other code changes its size while the loop runs\"): never { " +
		"const violation = new " + globalObject + rangeErrorTypeName + "(\"" + settings.ViolationPrefix +
		"the loop that reads \" + name + \" (\" + location + " +
		"\") was stopped: \" + reason + \", so the loop may never end\"); " +
		"violation.name = \"ContractViolation\"; throw violation; } "
}

// typedSource is the helper that checks the type of a value. Without a value there is
// nothing to read: the loop reads another one, as in text ?? "", or ends with an error of
// its own.
func (edits *fileEdits) typedSource() string {
	return functionKeyword + edits.prefix + typedHelper +
		"(held: any, kind: number, " + violationPlace + resultStart +
		"return typeof held === \"string\" || kind === " + strconv.Itoa(int(isList)) + " && " +
		edits.prefix + isArrayHelper + "()(held) || (kind === " + strconv.Itoa(int(isView)) + " || kind === " +
		strconv.Itoa(int(isList)) + ") && " +
		edits.prefix + isViewHelper + "()(held) || " + countedTest() +
		edits.isMissing() + " ? held : " +
		edits.prefix + grewHelper + "(name, location, \"the value is not what its type says\"); } "
}

// countedTest is the condition that a value has the length of a collection of a page.
func countedTest() string {
	return "kind === " + strconv.Itoa(int(isPageList)) + " && typeof held?.length === \"number\" && " +
		"held.length % 1 === 0 && held.length >= 0 && held.length <= " + strconv.Itoa(longestArray) + " || "
}

// placedSource is the helper that checks the place that indexOf of a list gives: -1, or an integer
// that is not in front of the start and that a list can have. A start below zero counts from the end,
// and a fraction is cut off, so both say nothing.
func (edits *fileEdits) placedSource() string {
	return functionKeyword + edits.prefix + placedHelper + "(place: any, start: any, " + violationPlace + resultStart +
		"return place === -1 || typeof place === \"number\" && place % 1 === 0 && place >= 0 && place < " +
		strconv.Itoa(longestArray) + " && !(start % 1 === 0 && place < start) ? place : " +
		edits.prefix + grewHelper + "(name, location, \"a search gives a place in front of its start\"); } "
}

// sizeSource is the helper that gives the size of a value. The lists of names and values of the
// platform, such as Headers, have none: their names are counted.
func (edits *fileEdits) sizeSource() string {
	counted := "held.length"
	if edits.countsPairs {
		counted = "held.length !== " + edits.missing() + " || typeof held.keys !== \"function\" ? held.length : " +
			edits.prefix + pairsHelper + "(held)"
	}

	return edits.pairsSource() + functionKeyword + edits.prefix + sizeHelper + heldParameter + violationPlace +
		"): number { " +
		"const isView = " + edits.prefix + isViewHelper + "()(held); const size: unknown = " +
		"isView ? held.buffer.maxByteLength ?? held.byteLength : " + edits.prefix + isArrayHelper +
		"()(held) || held.size === " + edits.missing() + " ? " + counted + " : held.size; " +
		"return typeof size === \"number\" && size <= (isView ? " + strconv.Itoa(longestBuffer) + " : " +
		strconv.Itoa(longestArray) + ") ? size : " + edits.stops() + "} "
}

// pairsSource is the helper that counts the names of a value without a size. It stops where no list
// can be longer.
func (edits *fileEdits) pairsSource() string {
	if !edits.countsPairs {
		return ""
	}

	return functionKeyword + edits.prefix + pairsHelper +
		"(held: any): number { const names = held.keys(); let size = 0; " +
		"while (size <= " + strconv.Itoa(longestArray) + " && !names.next().done) { size++; } return size; } "
}

func (edits *fileEdits) mappedSource() string {
	return functionKeyword + edits.prefix + mappedHelper + "(callback: any, " + violationPlace + resultStart +
		"return function (this: any, ...values: any[]): any { return " + edits.prefix + stepsHelper +
		"(callback.apply(this, values), " + givesHeld + ", name, location); }; } "
}

func (edits *fileEdits) comparedSource() string {
	return functionKeyword + edits.prefix + comparedHelper + heldParameter + violationPlace + resultStart +
		"return " + edits.isMissing() + " ? held : { get size(): any { return held.size; }, " +
		"has: (value: any): any => held.has(value), " +
		"keys: (): any => " + edits.prefix + stepsHelper +
		"(held, " + givesHeld + ".keys(), name, location) }; } "
}

func (edits *fileEdits) targetSource() string {
	return functionKeyword + edits.prefix + targetHelper + "(write: (held: any) => void" + resultStart +
		"return { set value(held: any) { write(held); } }; } "
}

func (edits *fileEdits) stepsSource() string {
	return functionKeyword + edits.prefix + stepsHelper + readingParameters + violationPlace +
		", limit?: any, lead = 0, added = 0" + resultStart + edits.givesMissing() +
		"return " + edits.prefix + countedHelper + "(held, read, name, location, limit, lead, added); } " +
		functionKeyword + "* " + edits.prefix + countedHelper + readingParameters + violationPlace +
		", limit: any, lead: number, added: number" + resultStart +
		"let rounds = lead > 0 ? 0 : (" + edits.roundsLimit() + ") + added; const most = rounds" + endStatement +
		"for (const element of read(held)) { if (lead > 0) { lead--; if (lead === 0) { yield element; rounds = " +
		edits.roundsLimit() + "; continue; } } else if (--rounds < 0 || added > 0 && " +
		sizeOfCounted("held") + " > most) { " + edits.stops() + "} yield element; } } "
}

// elementsSource is the helper that reads all elements at once. A list with the iterator of
// every list is read by its index, which costs less. Its length is asked before every step,
// as that iterator does.
func (edits *fileEdits) elementsSource() string {
	return functionKeyword + edits.prefix + elementsHelper + readingParameters + violationPlace + ", limit?: any" +
		resultStart + edits.givesMissing() +
		"let rounds = " + edits.roundsLimit() + "; const source = read(held); " +
		"const elements: any[] = []; " +
		"if (source === held && " + edits.prefix + isArrayHelper + "()(held) && held[" + edits.prefix + iteratorKey +
		"()] === " + edits.prefix + listIterator + "()) { " +
		"for (let index = 0; index < held.length; index++) { if (index >= rounds) { " + edits.stops() +
		"} elements[index] = held[index]; } return elements; } " +
		"for (const element of source) { if (--rounds < 0) { " + edits.stops() +
		"} elements[elements.length] = element; } return elements; } "
}

// indexedSource is the helper for a reader such as Array.from, which takes the elements of a value
// without an iterator by their indexes. It reads the length once, as the function of the library does
// (https://tc39.es/ecma262/multipage/indexed-collections.html#sec-array.from), so what the value says
// later about its length, or about an iterator, makes the reading no longer.
func (edits *fileEdits) indexedSource() string {
	return functionKeyword + edits.prefix + indexedHelper + "(counting: any" + resultStart +
		"return (held: any, read: any, " + violationPlace + ", limit?: any): any => { " + edits.givesMissing() +
		"const iterator = held[" + edits.prefix + iteratorKey + "()]; " +
		"return iterator === " + edits.missing() + " || iterator === null ? " + edits.prefix + byLengthHelper +
		"(held, name, location) : counting(held, read, name, location, limit); }; } " +
		functionKeyword + "* " + edits.prefix + byLengthHelper + heldParameter + violationPlace + resultStart +
		"const length = +held.length; if (length > " + strconv.Itoa(longestArray) + ") { " + edits.stops() + "} " +
		"for (let index = 0; index + 1 <= length; index++) { yield held[index]; } } "
}

func (edits *fileEdits) callbackSource() string {
	return functionKeyword + edits.prefix + callbackHelper +
		"(held: any, run: (held: any, counted: any) => any, " + violationPlace + ", added = 0" + resultStart +
		"let rounds = " + edits.isMissing() + " ? 0 : " + edits.prefix + sizeHelper +
		"(held, name, location) + added; const most = rounds; " +
		"return run(held, (callback: any): any => typeof callback !== \"function\" ? callback : " +
		"function (this: any, value: any, key: any, all: any): void { " +
		"if (--rounds < 0 || added > 0 && held.size > most) { " +
		edits.stops() + "} callback.call(this, value, key, all); }); } "
}

func (edits *fileEdits) limitSource() string {
	moves := func(direction limitGuard, isWrong string) string {
		return fmt.Sprintf("direction === %d ? %s : ", direction, isWrong)
	}

	return functionKeyword + edits.prefix + limitHelper +
		"(value: any, before: any, direction: number, " + violationPlace +
		"): any { if (typeof value !== \"number\" || (" +
		moves(neverRises, "value > before") + moves(neverFalls, "value < before") +
		moves(fallsAlways, "!(value < before && value >= 0 && value % 1 === 0)") +
		moves(risesAlways, "!(value > before && value <= "+strconv.Itoa(longestArray)+" && value % 1 === 0)") +
		"before === " + edits.missing() + " ? value > " + strconv.Itoa(longestArray) + " : value !== before)) { " +
		edits.stops() + "} return value; } "
}

// mostSource is the helper that checks a length to which other code may add some elements, and gives
// the largest one that may come.
func (edits *fileEdits) mostSource() string {
	return functionKeyword + edits.prefix + mostHelper + "(value: any, most: any, " + violationPlace +
		resultStart + "if (most === " + edits.missing() + ") { most = value + " +
		strconv.Itoa(settings.AddedRoundsLimit) + "; } " +
		"if (typeof value !== \"number\" || !(value <= most) || value > " + strconv.Itoa(longestArray) +
		") { " + edits.stops() + "} return most; } "
}
