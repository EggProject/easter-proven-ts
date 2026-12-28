package smt

import (
	"strings"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// IsShorter says that a text has fewer code units than another one.
func IsShorter(text, other Term) Term {
	return term("(< "+textLength(text)+settings.Space+textLength(other)+settings.CloseParenthesis, Boolean)
}

// HasOperationOn reports whether a term has an operation on numbers or on texts.
func HasOperationOn(operand Term, sort Sort) bool {
	if sort == String {
		return strings.Contains(operand.Text, "(str.") || strings.Contains(operand.Text, settings.QuotationMark)
	}

	return strings.Contains(operand.Text, "(fp") || strings.Contains(operand.Text, "to_fp")
}

// IsFilledLiteral reports whether a term is the literal of a text with at least one code unit.
func IsFilledLiteral(text Term) bool {
	return text.Sort == String && strings.HasPrefix(text.Text, settings.QuotationMark) &&
		text.Text != StringLiteral("").Text
}
