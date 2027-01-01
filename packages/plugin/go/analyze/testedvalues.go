package analyze

import (
	"slices"
	"strconv"
	"strings"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// valueKind is one of the kinds of values that a test in the program can tell apart for good: a value
// never changes its kind.
type valueKind int

// The kinds. typeof tells most of them apart, and Array.isArray the lists from the other objects
// (https://tc39.es/ecma262/multipage/ecmascript-language-expressions.html#sec-typeof-operator).
const (
	undefinedKind valueKind = 1 << iota
	nullValueKind
	trueKind
	falseKind
	numberKind
	bigintKind
	symbolKind
	functionKind
	listKind
	// Each of these is a class of the library that instanceof asks for. An object keeps its class as long
	// as nothing in the program changes a prototype.
	dateKind
	errorKind
	patternKind
	mapKind
	setKind
	otherObjectKind
	afterLastKind
	noKind         valueKind = 0
	everyKind                = afterLastKind - 1
	booleanKinds             = trueKind | falseKind
	absentKinds              = undefinedKind | nullValueKind
	ownObjectKinds           = listKind | dateKind | errorKind | patternKind | mapKind | setKind | otherObjectKind
	objectKinds              = ownObjectKinds | functionKind
	numericKinds             = numberKind | bigintKind
	presentKinds             = everyKind &^ absentKinds
	possiblyFalse            = absentKinds | falseKind | numericKinds
	possiblyTrue             = trueKind | symbolKind | objectKinds | numericKinds
)

// answer is what a condition gives.
type answer int

const (
	no answer = iota
	yes
)

// not is the other answer.
func (given answer) not() answer { return yes - given }

// testedValues are the kinds that a value can have, and the texts that it can be.
type testedValues struct {
	texts []string
	kinds valueKind
	// isOther says that the value can be each text that texts does not name, and none that it names.
	isOther bool
}

func everyValue() testedValues { return testedValues{kinds: everyKind, texts: nil, isOther: true} }

func onlyKinds(kinds valueKind) testedValues {
	return testedValues{kinds: kinds, texts: nil, isOther: false}
}

// truthyValues are the values that a condition takes for true, and falsyValues those it takes for false
// (https://tc39.es/ecma262/multipage/abstract-operations.html#sec-toboolean).
func truthyValues() testedValues {
	return testedValues{kinds: possiblyTrue, texts: []string{""}, isOther: true}
}

func falsyValues() testedValues {
	return testedValues{kinds: possiblyFalse, texts: []string{""}, isOther: false}
}

func onlyText(text string) testedValues {
	return testedValues{kinds: noKind, texts: []string{text}, isOther: false}
}

// everyText are all texts and some other kinds.
func everyText(kinds valueKind) testedValues {
	return testedValues{kinds: kinds, texts: nil, isOther: true}
}

// hasText reports whether a value can be a text.
func (one testedValues) hasText(text string) bool {
	return slices.Contains(one.texts, text) != one.isOther
}

func (one testedValues) isNothing() bool {
	return one.kinds == noKind && !one.isOther && len(one.texts) == settings.EmptyLength
}

// others are all values that are none of these.
func (one testedValues) others() testedValues {
	return testedValues{kinds: everyKind &^ one.kinds, texts: one.texts, isOther: !one.isOther}
}

func (one testedValues) and(other testedValues) testedValues {
	both := testedValues{kinds: one.kinds & other.kinds, texts: nil, isOther: one.isOther && other.isOther}

	for _, text := range append(slices.Clone(one.texts), other.texts...) {
		isIn := one.hasText(text) && other.hasText(text)
		if isIn != both.isOther && !slices.Contains(both.texts, text) {
			both.texts = append(both.texts, text)
		}
	}

	return both
}

func (one testedValues) or(other testedValues) testedValues {
	return one.others().and(other.others()).others()
}

// text tells two sets apart.
func (one testedValues) text() string {
	return strconv.Itoa(int(one.kinds)) + strconv.FormatBool(one.isOther) + strings.Join(one.texts, " ")
}

// isSingle reports whether a set has only one value: a value that is not equal to it is outside then.
func (one testedValues) isSingle() bool {
	switch one.kinds {
	case noKind:
		return !one.isOther && len(one.texts) == singleMember
	case undefinedKind, nullValueKind, trueKind, falseKind:
		return !one.isOther && len(one.texts) == settings.EmptyLength
	default:
		return false
	}
}

// equals reports whether two sets have the same values.
func (one testedValues) equals(other testedValues) bool {
	return one.and(other.others()).isNothing() && other.and(one.others()).isNothing()
}

// kindOfClass is the kind of the instances of a class of the library, or noKind.
func kindOfClass(name string) valueKind {
	switch name {
	case dateObject:
		return dateKind
	case errorTypeName:
		return errorKind
	case regularExpressionName:
		return patternKind
	case mapTypeName:
		return mapKind
	case setTypeName:
		return setKind
	default:
		return noKind
	}
}
