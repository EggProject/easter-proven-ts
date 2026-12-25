package analyze

import (
	"regexp"
	"strings"
)

// character is one part of a pattern that matches exactly one character: a
// class in brackets, an escape of a class, of a control character or of a sign,
// or the character itself.
const character = `(?:\[(?:\\.|[^\]\\])*\]|\\(?:[dDsSwWfnrtv]|[^0-9A-Za-z])|[^\\()\[\]{}*+?^$|])`

var (
	// escapedSign is a sign that an escape makes an ordinary character.
	escapedSign = regexp.MustCompile(`\\[^0-9A-Za-z]`)
	// needsCharacter is a pattern that starts with a character it cannot leave
	// out, behind any number of characters it can. A count in braces is not read.
	needsCharacter = regexp.MustCompile(`^(?:` + character + `[*?]\??)*` + character + `(?:$|[^*?{])`)
)

// matchesNoEmptyText reports whether the text of a regular expression literal is
// a pattern that can match only a text with a character. The answer is false for
// every form that is not read: alternatives, a pattern that starts with a group
// or an assertion, and the flag v, with which a class can hold an empty text.
func matchesNoEmptyText(literal string) bool {
	const delimiter, alternative, setsFlag = "/", "|", "v"

	end := strings.LastIndex(literal, delimiter)
	pattern, flags := literal[len(delimiter):end], literal[end:]

	return !strings.Contains(flags, setsFlag) &&
		!strings.Contains(escapedSign.ReplaceAllString(pattern, ""), alternative) &&
		needsCharacter.MatchString(pattern)
}
