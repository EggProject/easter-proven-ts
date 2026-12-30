package smt

import (
	"fmt"
	"math"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// The sizes of the bit vectors the bitwise operators work on.
const (
	// int32Bits is the size of the operands of the bitwise operators
	// (ECMAScript, ToInt32 and ToUint32).
	int32Bits = 32
	// modulus32 is 2^32, by which ToInt32 and ToUint32 take the remainder.
	modulus32 = 1 << int32Bits
	// integerBits holds every double truncated to an integer, with its sign: the
	// largest one is below 2^1024.
	integerBits = 1025
	// shortIntegerBits holds every integer up to 2^53 in magnitude, with its sign.
	shortIntegerBits = 55
	// shiftMask keeps the five bits of a shift count that JavaScript uses.
	shiftMask = 31
)

// The JavaScript bitwise operators.
const (
	unsignedShiftRight = ">>>"
	shiftLeft          = "<<"
	shiftRight         = ">>"
)

// bitwiseOperators maps each JavaScript operator on 32 bits to its SMT-LIB2
// operation on bit vectors.
func bitwiseOperators() map[string]string {
	return map[string]string{
		"&": "bvand", "|": "bvor", "^": "bvxor",
		shiftLeft: "bvshl", shiftRight: "bvashr", unsignedShiftRight: "bvlshr",
	}
}

// Bitwise applies a JavaScript bitwise or shift operator to two doubles: both
// become 32 bits (ToInt32), a shift count keeps its last five bits, and the
// result is an integer with a sign, except for >>>, whose result has none.
func Bitwise(operator string, left, right Term) Term {
	rightBits := right.toInt32()

	switch operator {
	case shiftLeft, shiftRight, unsignedShiftRight:
		rightBits = bitVector(
			"(bvand "+rightBits.Text+settings.Space+bitsLiteral(shiftMask).Text+settings.CloseParenthesis, rightBits,
		)
	default:
	}

	leftBits := left.toInt32()

	result := bitVector(settings.OpenParenthesis+bitwiseOperators()[operator]+settings.Space+leftBits.Text+
		settings.Space+rightBits.Text+settings.CloseParenthesis, leftBits, rightBits)
	if operator == unsignedShiftRight {
		return integerTerm("(_ to_fp_unsigned 11 53)", result)
	}

	return integerTerm("(_ to_fp 11 53)", result)
}

// BitwiseNot is the JavaScript operator ~.
func BitwiseNot(operand Term) Term {
	bits := operand.toInt32()

	return integerTerm("(_ to_fp 11 53)", bitVector("(bvnot "+bits.Text+settings.CloseParenthesis, bits))
}

// integerTerm is the double of a vector of 32 bits, which holds it exactly.
func integerTerm(conversion string, bits Term) Term {
	result := composed(settings.OpenParenthesis+conversion+" RNE "+bits.Text+settings.CloseParenthesis, Float, bits)
	result.origin = &origin{literal: nil, lengthOf: nil, bits: &bits, remainder: nil, bigInteger: false}

	return result
}

// toInt32 is the bit vector of ToInt32 of a double, which has the same bits as
// ToUint32: the double truncated, modulo 2^32, and 0 for NaN and the
// infinities. A long operand has a name, so that nested operators do not
// repeat it.
func (term *Term) toInt32() Term {
	if bits := term.madeFrom().bits; bits != nil {
		return *bits
	}

	if number, isLiteral := term.NumberLiteral(); isLiteral {
		return bitsLiteral(toUint32(number))
	}

	return bitVector(fmt.Sprintf(
		"(ite (or (fp.isNaN %[1]s) (fp.isInfinite %[1]s)) %[2]s (ite (fp.leq (fp.abs %[1]s) %[3]s) %[4]s %[5]s))",
		term.Text, bitsLiteral(settings.Zero).Text, Number(exactIntegerBound).Text,
		truncatedBits(term, shortIntegerBits), truncatedBits(term, integerBits),
	), *term)
}

// bitVector is a bit vector, which no variable of JavaScript holds, so it has no
// sort of its own.
func bitVector(text string, operands ...Term) Term { return composed(text, Float, operands...) }

// truncatedBits are the last 32 bits of the operand truncated to an integer of
// the size given.
func truncatedBits(operand *Term, size int) string {
	return fmt.Sprintf("((_ extract %d 0) ((_ fp.to_sbv %d) RTZ %s))", int32Bits-singleTerm, size, operand.Text)
}

// toUint32 is ToUint32 of a number that is known.
func toUint32(number float64) uint32 {
	if math.IsNaN(number) || math.IsInf(number, settings.EitherSign) {
		return settings.Zero
	}

	remainder := math.Mod(math.Trunc(number), modulus32)
	if remainder < settings.Zero {
		remainder += modulus32
	}

	return uint32(remainder)
}

func bitsLiteral(bits uint32) Term { return bitVector(fmt.Sprintf("#x%08x", bits)) }

// IsSafeInteger is Number.isSafeInteger for a double.
func IsSafeInteger(operand Term) Term {
	return And(IsInteger(operand), apply(Boolean, floatLessOrEqual, absolute(operand), Number(LargestSafeInteger)))
}

func absolute(operand Term) Term { return apply(Float, floatMagnitude, operand) }

func isInfinite(operand Term) Term { return apply(Boolean, floatIsInfinite, operand) }

func isZero(operand Term) Term { return apply(Boolean, floatIsZero, operand) }

// same is the equality of two doubles as values: NaN is the same as NaN, and
// -0 is not the same as 0.
func same(left, right Term) Term { return apply(Boolean, listSame, left, right) }

func implies(condition, consequence Term) Term { return Or(Not(condition), consequence) }
