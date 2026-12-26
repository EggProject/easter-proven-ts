package smt

import (
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// IsShorter says that a text has fewer code units than another one.
func IsShorter(text, other Term) Term {
	return term("(< "+textLength(text)+settings.Space+textLength(other)+settings.CloseParenthesis, Boolean)
}
