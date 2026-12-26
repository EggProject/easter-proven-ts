package analyze

import (
	"slices"
	"strings"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// alwaysMoves reports whether a regular expression literal has the flag g or y and
// cannot match the empty text, so that a match ends behind the place where the search
// began. What the search below does not know counts as empty.
func alwaysMoves(literal string) bool {
	const delimiter = "/"

	end := strings.LastIndex(literal, delimiter)
	if end < len(delimiter) || !strings.ContainsAny(literal[end:], "gy") {
		return false
	}

	flags := literal[end:]
	search := &consumption{
		source: []rune(
			literal[len(delimiter):end],
		),
		position:  settings.EmptyLength,
		isUnicode: strings.ContainsAny(flags, "uv"),
		hasSets:   strings.Contains(flags, "v"),
		isUnknown: false,
	}
	consumes := search.alternatives()

	return consumes && !search.isUnknown && search.position == len(search.source)
}

// consumption reads the source of a regular expression from the left to the right and
// finds out whether every match has at least one letter
// (https://tc39.es/ecma262/multipage/text-processing.html#sec-patterns).
type consumption struct {
	source    []rune
	position  int
	isUnicode bool
	// hasSets says that classes can stand in classes (the flag v).
	hasSets bool
	// isUnknown says that the source has something that the search does not know.
	isUnknown bool
}

// next takes a text when the source goes on with it.
func (search *consumption) next(text string) bool {
	expected := []rune(text)
	end := search.position + len(expected)
	if end > len(search.source) || !slices.Equal(search.source[search.position:end], expected) {
		return false
	}

	search.position += len(expected)

	return true
}

func (search *consumption) atEnd() bool { return search.position >= len(search.source) }

// alternatives reports whether each of a|b|c has a letter in every match.
func (search *consumption) alternatives() bool {
	consumes := search.alternative()
	for search.next("|") {
		other := search.alternative()
		consumes = consumes && other
	}

	return consumes
}

// alternative reports whether one of the terms that follow each other has a letter in
// every match.
func (search *consumption) alternative() bool {
	consumes := false

	for !search.isUnknown && !search.atEnd() &&
		search.source[search.position] != '|' && search.source[search.position] != ')' {
		term := search.term()
		consumes = search.isRepeated() && term || consumes
	}

	return consumes
}

// isRepeated takes the quantifier behind a term, if there is one, and reports whether
// the term occurs at least once.
func (search *consumption) isRepeated() bool {
	occurs := true

	switch {
	case search.next("*"), search.next("?"):
		occurs = false
	case search.next("+"):
	default:
		least, isCount := search.count()
		if !isCount {
			return true
		}

		occurs = strings.Trim(least, "0") != ""
	}

	search.next("?")

	return occurs
}

// count takes {least}, {least,} or {least,most} and gives the digits of least. Any
// other brace is an ordinary letter.
func (search *consumption) count() (string, bool) {
	start := search.position
	if !search.next("{") {
		return "", false
	}

	least := search.digits()
	if least != "" && search.next(",") {
		search.digits()
	}

	if least == "" || !search.next("}") {
		search.position = start

		return "", false
	}

	return least, true
}

func (search *consumption) digits() string { return search.while("0123456789") }

// while takes the letters that are among the accepted ones.
func (search *consumption) while(accepted string) string {
	start := search.position
	for !search.atEnd() && strings.ContainsRune(accepted, search.source[search.position]) {
		search.position++
	}

	return string(search.source[start:search.position])
}

// term takes one term without its quantifier and reports whether every match of it has
// a letter.
func (search *consumption) term() bool {
	switch {
	case search.next("^"), search.next("$"):
		return false
	case search.next("("):
		return search.group()
	case search.next("["):
		return search.class()
	case search.next(`\`):
		return search.escape()
	default:
		search.position++

		return true
	}
}

// group takes a group behind its opening parenthesis. One that only looks ahead or
// back has no letter of its own.
func (search *consumption) group() bool {
	looks := search.next("?=") || search.next("?!") || search.next("?<=") || search.next("?<!")

	switch {
	case looks:
	case search.next("?<"):
		search.name(">")
	case search.next("?"):
		// The flags of a group, such as (?i-s:a), or none.
		search.while("ims-")

		search.isUnknown = search.isUnknown || !search.next(":")
	default:
	}

	consumes := search.alternatives()
	search.isUnknown = search.isUnknown || !search.next(")")

	return consumes && !looks
}

// name takes a name and the letter behind it. Without the flags u and v, the start of
// such an escape can also be ordinary letters, so everything else is not known.
func (search *consumption) name(end string) {
	search.while("abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_$=")

	search.isUnknown = search.isUnknown || !search.next(end)
}

// class takes a class behind its opening bracket. It stands for one letter, but with
// the flag v also for whole texts, and \q{} can name the empty one.
func (search *consumption) class() bool {
	const oneClass = 1

	consumes := true

	for depth := oneClass; depth > settings.EmptyLength; {
		switch {
		case search.atEnd():
			search.isUnknown = true

			return false
		case search.next("]"):
			depth--
		case search.hasSets && search.next("["):
			depth++
		case search.next(`\`):
			consumes = consumes && (!search.hasSets || !search.next("q"))
			search.position++
		default:
			search.position++
		}
	}

	return consumes
}

// escape takes what stands behind a backslash. A border of a word and a reference to a
// group, which can be empty, have no letter in every match.
func (search *consumption) escape() bool {
	if search.atEnd() {
		search.isUnknown = true

		return false
	}

	const digitsOfByte = 2

	letter := search.source[search.position]
	search.position++

	switch {
	case letter == '0':
		// Digits behind it make one letter together with it.
		return search.digits() == ""
	case strings.ContainsRune(`dDsSwWtnvfr^$\.*+?()[]{}|/-`, letter):
		return true
	case letter == 'b' || letter == 'B':
		return false
	case letter >= '1' && letter <= '9':
		search.digits()

		return false
	case letter == 'k':
		search.isUnknown = search.isUnknown || !search.next("<")
		search.name(">")

		return false
	case letter == 'x':
		return search.hexadecimal(digitsOfByte)
	case letter == 'u':
		return search.unicode()
	case (letter == 'p' || letter == 'P') && search.isUnicode:
		search.isUnknown = search.isUnknown || !search.next("{")
		search.name("}")

		return true
	default:
		search.isUnknown = true

		return false
	}
}

// hexadecimal takes the digits of an escape. Without all of them the letter stands for
// itself, and what follows is no part of the escape.
func (search *consumption) hexadecimal(length int) bool {
	start := search.position
	if digits := search.while("0123456789abcdefABCDEF"); len(digits) < length {
		search.position = start
	} else {
		search.position = start + length
	}

	return true
}

// unicode takes the escape of a letter behind \u. Two of them can stand for one letter
// together, and a quantifier then belongs to both.
func (search *consumption) unicode() bool {
	const digitsOfUnit = 4

	if search.isUnicode && search.next("{") {
		search.name("}")

		return true
	}

	search.hexadecimal(digitsOfUnit)

	if search.isUnicode && search.next(`\u`) {
		if search.next("{") {
			search.name("}")
		} else {
			search.hexadecimal(digitsOfUnit)
		}

		// Whether the two are one letter is not looked at: without a quantifier that
		// allows none of them, both cases have a letter.
	}

	return true
}
