package analyze

import (
	"math"
	"slices"
	"strconv"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// executedKind says what an execution knows about a value.
type executedKind int

const (
	unknownKind executedKind = iota
	undefinedKind
	nullKind
	numberKind
	textKind
	booleanKind
	objectKind
)

type executedValue struct {
	object  *executedObject
	text    string
	number  float64
	kind    executedKind
	boolean bool
}

// executedForm says what an object is.
type executedForm int

const (
	plainForm executedForm = iota
	listForm
	setForm
	mapForm
	functionForm
	generatorForm
	// viewForm is an iterator over an array, a Set or a Map.
	viewForm
	// promiseForm is a promise that is settled.
	promiseForm
)

type executedObject struct {
	// function is the code of a function or of a generator, with the scope it runs
	// in.
	function *shimast.Node
	scope    *executionScope
	// fields are the fields of an object, in the order of names.
	fields map[string]executedValue
	// viewed is what an iterator reads, or what a promise is settled with, and view
	// the method that made the iterator.
	viewed *executedValue
	view   string
	names  []string
	// elements are the elements of an array.
	elements []executedValue
	// entries are the ones of a Set or a Map; one that was taken away stays, so
	// that a traversal keeps its place.
	entries  []*executedEntry
	position int
	kind     executedForm
	// finished says that a generator has ended, or that a promise is rejected.
	finished bool
}

type executedEntry struct {
	key       executedValue
	content   executedValue
	isRemoved bool
}

func newObject(kind executedForm) *executedObject {
	return &executedObject{
		function: nil, scope: nil, fields: map[string]executedValue{}, viewed: nil, view: "", names: nil, elements: nil,
		entries: nil, position: settings.Zero, kind: kind, finished: false,
	}
}

func plainValue(kind executedKind) executedValue {
	return executedValue{object: nil, text: "", number: settings.Zero, kind: kind, boolean: false}
}

func unknownExecuted() executedValue { return plainValue(unknownKind) }

func undefinedValue() executedValue { return plainValue(undefinedKind) }

func numberValue(number float64) executedValue {
	result := plainValue(numberKind)
	result.number = number

	return result
}

func textValue(text string) executedValue {
	result := plainValue(textKind)
	result.text = text

	return result
}

func booleanValue(boolean bool) executedValue {
	result := plainValue(booleanKind)
	result.boolean = boolean

	return result
}

func valueOfObject(object *executedObject) executedValue {
	result := plainValue(objectKind)
	result.object = object

	return result
}

func listValue(elements []executedValue) executedValue {
	list := newObject(listForm)
	list.elements = elements

	return valueOfObject(list)
}

func functionValue(function *shimast.Node, scope *executionScope) executedValue {
	object := newObject(functionForm)
	object.function, object.scope = function, scope

	return valueOfObject(object)
}

// settledValue is a promise that is settled with a value, or with an error.
func settledValue(content executedValue, isRejected bool) executedValue {
	promise := newObject(promiseForm)
	promise.viewed, promise.finished = &content, isRejected

	return valueOfObject(promise)
}

func (current *executedValue) is(kind executedForm) bool {
	return current.kind == objectKind && current.object.kind == kind
}

func (current *executedValue) isFunction() bool { return current.is(functionForm) }

// isFlat reports whether a value holds no other object than functions, so that
// nothing can change it behind another name.
func (current *executedValue) isFlat() bool {
	if current.kind != objectKind || current.isFunction() {
		return true
	}

	parts := slices.Clone(current.object.elements)
	for _, name := range current.object.names {
		parts = append(parts, current.object.fields[name])
	}

	for _, entry := range current.object.entries {
		parts = append(parts, entry.key, entry.content)
	}

	return !slices.ContainsFunc(parts, func(part executedValue) bool {
		return part.kind == objectKind && !part.isFunction()
	})
}

func (object *executedObject) write(name string, content executedValue) {
	if !slices.Contains(object.names, name) {
		object.names = append(object.names, name)
	}

	object.fields[name] = content
}

// live are the entries of a Set or a Map.
func (object *executedObject) live() []*executedEntry {
	var found []*executedEntry

	for _, entry := range object.entries {
		if !entry.isRemoved {
			found = append(found, entry)
		}
	}

	return found
}

// find is the entry with a key, or nil. It reports false when it is not known
// whether two keys are the same.
func (object *executedObject) find(key executedValue) (*executedEntry, bool) {
	for _, entry := range object.live() {
		same := sameValue(entry.key, key)
		if !same.isKnown {
			return nil, false
		}

		if same.isTrue || entry.key.isNaN() && key.isNaN() {
			return entry, true
		}
	}

	return nil, key.kind != unknownKind
}

func (current *executedValue) isNaN() bool {
	return current.kind == numberKind && math.IsNaN(current.number)
}

// answer is what a run knows about a question with the answers yes and no.
type answer struct {
	isTrue, isKnown bool
}

func answered(isTrue bool) answer { return answer{isTrue: isTrue, isKnown: true} }

func notKnown() answer { return answer{isTrue: false, isKnown: false} }

// sameValue is the operator ===. The answer is not known when a value is not.
func sameValue(left, right executedValue) answer {
	if left.kind == unknownKind || right.kind == unknownKind {
		return notKnown()
	}

	if left.kind != right.kind {
		return answered(false)
	}

	switch left.kind {
	case numberKind:
		return answered(left.number == right.number)
	case textKind:
		return answered(left.text == right.text)
	case booleanKind:
		return answered(left.boolean == right.boolean)
	case objectKind:
		return answered(left.object == right.object)
	default:
		return answered(true)
	}
}

// truth is whether a condition takes a value for true. The answer is not known when the
// value is not.
func (current *executedValue) truth() answer {
	switch current.kind {
	case unknownKind:
		return notKnown()
	case undefinedKind, nullKind:
		return answered(false)
	case numberKind:
		return answered(current.number != settings.Zero && !math.IsNaN(current.number))
	case textKind:
		return answered(current.text != "")
	case booleanKind:
		return answered(current.boolean)
	default:
		return answered(true)
	}
}

const (
	// A number between these two is written without an exponent in JavaScript and
	// in Go.
	largestPlainNumber  = 1e21
	smallestPlainNumber = 1e-6
	// shortestDigits asks for the fewest digits that give the same number.
	shortestDigits = -1
)

// asText is the text that a value becomes in a concatenation, when it is known.
func (current *executedValue) asText() (string, bool) {
	switch current.kind {
	case textKind:
		return current.text, true
	case booleanKind:
		return strconv.FormatBool(current.boolean), true
	case undefinedKind:
		return undefinedText, true
	case nullKind:
		return "null", true
	case numberKind:
		return plainNumberText(current.number)
	default:
		return "", false
	}
}

func plainNumberText(number float64) (string, bool) {
	size := math.Abs(number)

	switch {
	case number == settings.Zero:
		return "0", true
	case size >= smallestPlainNumber && size < largestPlainNumber:
		return strconv.FormatFloat(number, 'f', shortestDigits, settings.DoubleBits), true
	default:
		return "", false
	}
}

// describe writes a value for a message and for the comparison of two states: 0
// and -0 are two values.
func (current *executedValue) describe() string {
	switch current.kind {
	case unknownKind:
		return "?"
	case textKind:
		return strconv.Quote(current.text)
	case numberKind:
		return strconv.FormatFloat(current.number, 'g', shortestDigits, settings.DoubleBits)
	case objectKind:
		return current.object.describe()
	default:
		text, _ := current.asText()

		return text
	}
}

// describe writes an object for a message.
func (object *executedObject) describe() string {
	switch object.kind {
	case listForm:
		parts := make([]string, settings.EmptyLength, len(object.elements))
		for _, element := range object.elements {
			parts = append(parts, element.short())
		}

		return "[" + strings.Join(parts, ", ") + "]"
	case setForm, mapForm:
		return object.describeEntries()
	case generatorForm, viewForm:
		return "an iterator"
	default:
		return "an object"
	}
}

func (object *executedObject) describeEntries() string {
	entries := object.live()
	parts := make([]string, settings.EmptyLength, len(entries))

	for _, entry := range entries {
		part := entry.key.short()
		if object.kind == mapForm {
			part += " => " + entry.content.short()
		}

		parts = append(parts, part)
	}

	return "{" + strings.Join(parts, ", ") + "}"
}

// short is describe without the parts of an object.
func (current *executedValue) short() string {
	if current.kind == objectKind {
		return "..."
	}

	return current.describe()
}
