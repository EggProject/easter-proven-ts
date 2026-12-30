package analyze

import (
	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

const nullText = "null"

// valueKinds are the kinds of values that an expression can have at run time.
type valueKinds uint8

const (
	numberValues valueKinds = 1 << iota
	textValues
	booleanValues
	undefinedValues
	nullValues
	bigIntegerValues
	// objectValues are objects, functions and symbols.
	objectValues

	noValues      valueKinds = 0
	plainValues              = numberValues | textValues | booleanValues
	missingValues            = undefinedValues | nullValues
	anyValues                = plainValues | missingValues | bigIntegerValues | objectValues
)

// within reports whether every one of the kinds is one of the allowed.
func (kinds valueKinds) within(allowed valueKinds) bool { return kinds&^allowed == noValues }

// kindsOfType are all kinds that a value of a type can have. An object type such as {} or
// { length: number } also has numbers and texts.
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
		case flags&shimchecker.TypeFlagsBigIntLike != noFlags:
			kinds |= bigIntegerValues
		case flags&shimchecker.TypeFlagsNever != noFlags:
			// No value has this type.
		default:
			kinds |= wholeKinds(flags, anyValues)
		}
	}

	return kinds
}

// certainKindsOfType are the kinds that a type has with all their values. When a test leaves a
// member of a union out, it has ruled out these and no other: price === "none" leaves "none"
// out for every other text, and typeof price === "object" leaves an interface out for a function.
func (analyzer *Analyzer) certainKindsOfType(current *shimchecker.Type) valueKinds {
	kinds, booleans := noValues, settings.EmptyLength

	for _, part := range analyzer.unionParts(current) {
		if part.Flags()&shimchecker.TypeFlagsBooleanLiteral != noFlags {
			booleans++
		}

		kinds |= wholeKinds(part.Flags(), noValues)
	}

	// TypeScript has the union of true and false for boolean.
	const bothBooleans = 2
	if booleans == bothBooleans {
		kinds |= booleanValues
	}

	return kinds
}

// wholeKinds are the kinds of a type that has all their values, or others for another type.
func wholeKinds(flags shimchecker.TypeFlags, others valueKinds) valueKinds {
	switch {
	case flags&shimchecker.TypeFlagsNumber != noFlags:
		return numberValues
	case flags&shimchecker.TypeFlagsString != noFlags:
		return textValues
	case flags&shimchecker.TypeFlagsBigInt != noFlags:
		return bigIntegerValues
	case flags&shimchecker.TypeFlagsUndefined != noFlags:
		return undefinedValues
	case flags&shimchecker.TypeFlagsNull != noFlags:
		return nullValues
	case flags&(shimchecker.TypeFlagsAny|shimchecker.TypeFlagsUnknown) != noFlags:
		return anyValues
	default:
		return others
	}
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
	case nullText:
		return nullValues
	case bigIntegerName:
		return bigIntegerValues
	default:
		return objectValues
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
	case shimast.KindBarBarToken, shimast.KindBarBarEqualsToken:
		return left&^missingValues | right
	case shimast.KindQuestionQuestionToken, shimast.KindQuestionQuestionEqualsToken:
		if left.within(plainValues) {
			return left
		}

		return left&^missingValues | right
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
		return numberKinds(left, right)
	}
}

// numberKinds are the kinds of a calculation: a bigint only when both values can become one.
func numberKinds(left, right valueKinds) valueKinds {
	const becomeBigInteger = bigIntegerValues | objectValues

	if left&becomeBigInteger == noValues || right&becomeBigInteger == noValues {
		return numberValues
	}

	return numberValues | bigIntegerValues
}

// addedKinds is combinedKinds for +, which gives a text as soon as one side is one. An object
// can become a text, a number or a bigint.
func addedKinds(left, right valueKinds) valueKinds {
	if left == textValues || right == textValues {
		return textValues
	}

	kinds := numberKinds(left, right)
	if (left|right)&(textValues|objectValues) != noValues {
		kinds |= textValues
	}

	return kinds
}
