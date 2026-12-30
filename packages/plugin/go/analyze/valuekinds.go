package analyze

import (
	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// valueKinds are the kinds of values that an expression can have at run time.
type valueKinds uint8

const (
	numberValues valueKinds = 1 << iota
	textValues
	booleanValues
	undefinedValues
	// otherValues are null, a bigint, a symbol, an object and a function.
	otherValues

	noValues  valueKinds = 0
	anyValues            = numberValues | textValues | booleanValues | undefinedValues | otherValues
)

// within reports whether every one of the kinds is one of the allowed.
func (kinds valueKinds) within(allowed valueKinds) bool { return kinds&^allowed == noValues }

// kindsOfType are the kinds that TypeScript names for a value. It is no proof of them.
func (analyzer *Analyzer) kindsOfType(current *shimchecker.Type) valueKinds {
	kinds := noValues

	for _, part := range analyzer.unionParts(current) {
		switch flags := part.Flags(); {
		case flags&shimchecker.TypeFlagsNumberLike != noFlags:
			kinds |= numberValues
		case flags&shimchecker.TypeFlagsStringLike != noFlags:
			kinds |= textValues
		case flags&shimchecker.TypeFlagsBooleanLike != noFlags:
			kinds |= booleanValues
		case flags&shimchecker.TypeFlagsUndefined != noFlags:
			kinds |= undefinedValues
		case flags&shimchecker.TypeFlagsNever == noFlags:
			return anyValues
		default:
		}
	}

	return kinds
}

// checkedKinds are the kinds that the check at run time lets through for a declared type.
func checkedKinds(declared *shape) valueKinds {
	switch {
	case !comparesNames(declared):
		return anyValues
	case declared.kind == shapeUnion:
		kinds := noValues
		for _, member := range declared.members {
			kinds |= checkedKinds(member)
		}

		return kinds
	case declared.kind == shapeIntersection:
		kinds := anyValues
		for _, member := range declared.members {
			kinds &= checkedKinds(member)
		}

		return kinds
	default:
		return kindsOfPrimitive(primitiveOf(declared))
	}
}

func kindsOfPrimitive(primitive string) valueKinds {
	switch primitive {
	case settings.NumberName:
		return numberValues
	case settings.StringName:
		return textValues
	case primitiveBoolean:
		return booleanValues
	case undefinedText:
		return undefinedValues
	default:
		return otherValues
	}
}

// combinedKinds are the kinds of the result of an operator between two values, or of the
// compound assignment with it.
func combinedKinds(operator shimast.Kind, left, right valueKinds) valueKinds {
	switch operator {
	case shimast.KindCommaToken, shimast.KindEqualsToken:
		return right
	case shimast.KindAmpersandAmpersandToken, shimast.KindAmpersandAmpersandEqualsToken:
		return left | right
	case shimast.KindBarBarToken, shimast.KindBarBarEqualsToken,
		shimast.KindQuestionQuestionToken, shimast.KindQuestionQuestionEqualsToken:
		return left&^undefinedValues | right
	case shimast.KindPlusToken, shimast.KindPlusEqualsToken:
		return addedKinds(left, right)
	case shimast.KindInKeyword, shimast.KindInstanceOfKeyword:
		return booleanValues
	default:
		return calculatedKinds(operator, left, right)
	}
}

// calculatedKinds is combinedKinds for the operators that make a boolean or a number of their
// values. A calculation with two bigints gives a bigint, and one with a bigint and another value
// throws. >>> throws for every bigint.
func calculatedKinds(operator shimast.Kind, left, right valueKinds) valueKinds {
	isArithmetic := arithmeticOperators()[operator] != "" || compoundOperators()[operator] != ""

	switch {
	case isComparison(operator) || relationOperators()[operator] != "":
		return booleanValues
	case !isArithmetic:
		return anyValues
	case operator == shimast.KindGreaterThanGreaterThanGreaterThanToken ||
		operator == shimast.KindGreaterThanGreaterThanGreaterThanEqualsToken:
		return numberValues
	default:
		return numberValues | left&right&otherValues
	}
}

// addedKinds is combinedKinds for +, which gives a text as soon as one side is one. An object
// can become a text, a number or a bigint.
func addedKinds(left, right valueKinds) valueKinds {
	if left == textValues || right == textValues {
		return textValues
	}

	kinds := numberValues | left&right&otherValues
	if !(left | right).within(numberValues | booleanValues | undefinedValues) {
		kinds |= textValues
	}

	return kinds
}
