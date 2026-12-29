package smt_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// oneLetter is a number for the terms of these tests.
const oneLetter = 1

// TestHasOperationOn verifies that a term with an operation on texts is told apart from one with
// an operation on numbers, and that a name has neither.
func TestHasOperationOn(test *testing.T) {
	test.Parallel()

	text, number := smt.Variable("text", smt.String), smt.Variable("number", smt.Float)
	sum := smt.Arithmetic("+", number, smt.Number(oneLetter))

	for _, asked := range []struct {
		term smt.Term
		sort smt.Sort
		want bool
	}{
		{term: text, sort: smt.String, want: false},
		{term: smt.StringLiteral("a"), sort: smt.String, want: true},
		{term: sum, sort: smt.String, want: false},
		{term: number, sort: smt.Float, want: false},
		{term: sum, sort: smt.Float, want: true},
	} {
		if smt.HasOperationOn(asked.term, asked.sort) != asked.want {
			test.Errorf("%s has an operation on %v: want %t", asked.term.Text, asked.sort, asked.want)
		}
	}
}

// TestIsShorterDefinesItsTexts verifies that the question about two long texts declares every
// name that stands in place of one of them.
func TestIsShorterDefinesItsTexts(test *testing.T) {
	test.Parallel()

	letter := smt.Variable("letter", smt.String)

	text := smt.Concatenate(letter, letter)
	for strings.HasPrefix(text.Text, settings.OpenParenthesis) {
		text = smt.Concatenate(text, letter)
	}

	if !slices.Contains(smt.Symbols(smt.IsShorter(letter, text)), "str.++") {
		test.Error("the text has a name that nothing defines")
	}
}

// TestIsFilledLiteral verifies that only a written text with a code unit counts: the empty text
// is found at every place of another one.
func TestIsFilledLiteral(test *testing.T) {
	test.Parallel()

	if !smt.IsFilledLiteral(smt.StringLiteral("a")) {
		test.Error("a text with a letter does not count")
	}

	for _, other := range []smt.Term{smt.StringLiteral(""), smt.Variable("text", smt.String), smt.Number(oneLetter)} {
		if smt.IsFilledLiteral(other) {
			test.Errorf("%s counts", other.Text)
		}
	}
}
