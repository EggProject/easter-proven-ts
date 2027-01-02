package smt

import (
	"strconv"
	"strings"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// scriptParts are the parts of the formulas of one script, each once. A part that stands in more
// than one place gets a name where the script needs it for the first time (:named, SMT-LIB 2.7,
// 4.1.6). A let holds for one assertion only, so a program with many paths writes the conditions
// of the earlier paths in each of them. z3 meets the parts in the same order in both forms, but
// it needs other steps with names: twenty times as many for one text of
// tests/fixtures/long-formulas. So only a script that is too long gets names.
type scriptParts struct {
	// numbers are the places of the parts in all, by their words and the numbers of their parts.
	numbers map[string]int
	// defined are the places of the definitions, by their names.
	defined map[string]int
	all     []scriptPart
}

// scriptPart is a word or a list of other parts.
type scriptPart struct {
	word  string
	inner []int
	// length is how long the text is without names, up to the length from which on a part gets one.
	length  int
	places  int
	isNamed bool
}

// writtenOnce writes formulas with a name for every part that stands in more than one place.
func writtenOnce(formulas []Term) []string {
	parts := scriptParts{numbers: map[string]int{}, defined: map[string]int{}, all: nil}

	roots := make([]int, len(formulas))
	for index, formula := range formulas {
		roots[index] = parts.read(formula)
		parts.all[roots[index]].places++
	}

	texts := make([]string, len(formulas))

	for index, root := range roots {
		var builder strings.Builder

		parts.write(&builder, root)
		texts[index] = builder.String()
	}

	return texts
}

// read is the place of a term.
func (parts *scriptParts) read(current Term) int {
	open := [][]int{nil}

	for index := settings.StartOfText; index < len(current.Text); {
		start, last := index, len(open)-singleTerm
		index++

		switch character := current.Text[start]; {
		case character == '(':
			open = append(open, nil)
		case character == ')':
			list := parts.list(open[last])
			open = open[:last]
			open[last-singleTerm] = append(open[last-singleTerm], list)
		case isSeparator(character):
		default:
			index = wordEnd(current.Text, start)
			open[last] = append(open[last], parts.word(current.Text[start:index], current.uses))
		}
	}

	return open[settings.FirstElement][settings.FirstElement]
}

func wordEnd(text string, start int) int {
	if text[start] == '"' {
		return stringLiteralEnd(text, start)
	}

	return symbolEnd(text, start)
}

// word is the place of a word, and for the name of a definition that of its content.
func (parts *scriptParts) word(text string, uses *definitions) int {
	if !strings.HasPrefix(text, settings.SharedNamePrefix) {
		return parts.place(text, &scriptPart{
			word: text, inner: nil, length: len(text), places: settings.EmptyLength, isNamed: false,
		})
	}

	if known, found := parts.defined[text]; found {
		return known
	}

	content := parts.read(uses.find(text).content)
	parts.defined[text] = content

	return content
}

func (parts *scriptParts) list(inner []int) int {
	var key strings.Builder

	length := len(inner)

	for _, part := range inner {
		key.WriteString(settings.OpenParenthesis + strconv.Itoa(part))

		length += parts.all[part].length
	}

	return parts.place(key.String(), &scriptPart{
		word: "", inner: inner, length: min(length, settings.LongestRepeatedText),
		places: settings.EmptyLength, isNamed: false,
	})
}

// place is where a part stands in all. A new one counts its own parts.
func (parts *scriptParts) place(key string, created *scriptPart) int {
	if known, found := parts.numbers[key]; found {
		return known
	}

	for _, part := range created.inner {
		parts.all[part].places++
	}

	parts.numbers[key] = len(parts.all)
	parts.all = append(parts.all, *created)

	return parts.numbers[key]
}

// write writes a part, with its name when it has one.
func (parts *scriptParts) write(builder *strings.Builder, place int) {
	part := &parts.all[place]
	name := settings.PriorNamePrefix + strconv.Itoa(place)

	switch {
	case part.inner == nil:
		builder.WriteString(part.word)
	case part.isNamed:
		builder.WriteString(name)
	case part.places > singleTerm && part.length > settings.LongestPartWithoutName && parts.isTerm(part):
		builder.WriteString("(! ")
		parts.writeList(builder, part)
		builder.WriteString(" :named " + name + settings.CloseParenthesis)

		part.isNamed = true
	default:
		parts.writeList(builder, part)
	}
}

func (parts *scriptParts) writeList(builder *strings.Builder, part *scriptPart) {
	builder.WriteString(settings.OpenParenthesis)

	for index, inner := range part.inner {
		if index > settings.FirstElement {
			builder.WriteString(settings.Space)
		}

		parts.write(builder, inner)
	}

	builder.WriteString(settings.CloseParenthesis)
}

// isTerm reports whether a list is a term, and not the name of an operation, such as (_ to_fp 11 53).
func (parts *scriptParts) isTerm(list *scriptPart) bool {
	return parts.all[list.inner[settings.FirstElement]].word != indexedHead
}

// indexedHead is the first word of the name of an operation or a value with numbers in it.
const indexedHead = "_"
