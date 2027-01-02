package smt

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// definition is a part of a term that stands in a query once, under a name.
// The name is a function of the text, so equal parts have equal names whatever
// order they are built in.
type definition struct {
	symbols func() []string
	name    string
	content Term
}

// definitions are the definitions a text names, each once, in the order of their names. A term holds a
// pointer to them, so that a term without any stays small.
type definitions struct{ all []*definition }

// named returns the term under a name when its text is long: a term that
// takes it twice then repeats the name and not the text. A term is a tree
// whose parts are used many times (each condition that changes a variable
// uses its value twice), so its text would grow exponentially.
func named(current Term) Term {
	if len(current.Text) <= settings.LongestRepeatedText {
		return current
	}

	sum := sha256.Sum256([]byte(current.Text))
	created := &definition{
		name:    settings.SharedNamePrefix + hex.EncodeToString(sum[:settings.SharedNameHashBytes]),
		content: termWith(current.Text, current.Sort, current.uses),
		symbols: nil,
	}
	created.symbols = sync.OnceValue(func() []string { return distinct(Symbols(created.content)) })
	current.Text, current.uses = created.name, &definitions{all: []*definition{created}}

	return current
}

// namedParts gives a name to every long list in a text that was not put
// together by apply, from the inside out. So a term has one text, whatever way
// it was made, and two equal terms still have equal texts.
func namedParts(current Term) Term {
	if len(current.Text) <= settings.LongestRepeatedText {
		return current
	}

	parts := listParts(current.Text)
	if len(parts) == settings.EmptyLength {
		return current
	}

	uses := current.uses

	for index, argument := range parts[settings.FirstElement+singleTerm:] {
		part := namedParts(termWith(argument, current.Sort, current.uses))
		parts[index+singleTerm] = part.Text
		uses = uses.joined(part.uses)
	}

	current.Text = settings.OpenParenthesis + strings.Join(parts, settings.Space) + settings.CloseParenthesis
	current.uses = uses

	return named(current)
}

// usesOf are the definitions the terms name.
func usesOf(terms ...Term) *definitions {
	var uses *definitions

	for _, current := range terms {
		uses = uses.joined(current.uses)
	}

	return uses
}

func (uses *definitions) joined(added *definitions) *definitions {
	if uses == nil || added == nil || uses == added {
		return cmp.Or(uses, added)
	}

	all := merged(uses.all, added.all)

	// Most terms name what one of their parts names, and share its list.
	switch len(all) {
	case len(uses.all):
		return uses
	case len(added.all):
		return added
	default:
		return &definitions{all: slices.Clip(all)}
	}
}

// merged are the definitions of two lists, each once, in the order of their names.
func merged(one, other []*definition) []*definition {
	all := make([]*definition, settings.EmptyLength, len(one)+len(other))

	for len(one) > settings.EmptyLength && len(other) > settings.EmptyLength {
		first, second := one[settings.FirstElement], other[settings.FirstElement]

		if first.name <= second.name {
			all, one = append(all, first), one[singleTerm:]
		} else {
			all = append(all, second)
		}

		if second.name <= first.name {
			other = other[singleTerm:]
		}
	}

	return append(append(all, one...), other...)
}

func (uses *definitions) find(name string) *definition {
	if uses == nil {
		return nil
	}

	index, found := slices.BinarySearchFunc(uses.all, name, func(current *definition, wanted string) int {
		return strings.Compare(current.name, wanted)
	})
	if !found {
		return nil
	}

	return uses.all[index]
}

// distinct are the symbols, each once. A definition keeps them as long as it lives, so they get
// a list of their own, without the room of the repeated ones.
func distinct(symbols []string) []string {
	seen := map[string]bool{}

	return slices.Clone(slices.DeleteFunc(symbols, func(symbol string) bool {
		known := seen[symbol]
		seen[symbol] = true

		return known
	}))
}

// sharing writes one formula with every definition it needs once, in a let
// around the formula (SMT-LIB 2.7, 3.6.1). The number of steps z3 needs
// depends on the order in which it meets the parts of the formula for the
// first time, because it numbers them in this order. So before a definition
// come the parts that stand before it in the formula, each in a let of its
// own: z3 then meets every part in the order of the formula without names.
type sharing struct {
	named   map[string]bool
	opening strings.Builder
	// read are the arguments already read of the lists around the current
	// place, the outermost list first.
	read [][]string
}

// AreLonger reports whether the parts of formulas, each once, are longer than a limit. Formulas
// that are longer than what z3 can decide with its memory are not even written, which would take
// longer than the answer.
func AreLonger(formulas []Term, limit int) bool {
	length, known := settings.EmptyLength, map[string]bool{}

	for waiting := slices.Clone(formulas); len(waiting) > settings.EmptyLength && length <= limit; {
		last := len(waiting) - singleTerm
		current := waiting[last]
		waiting = append(waiting[:last], current.uses.unknown(known)...)
		length += len(current.Text)
	}

	return length > limit
}

// unknown are the contents of the definitions that are not known yet, which are known then.
func (uses *definitions) unknown(known map[string]bool) []Term {
	if uses == nil {
		return nil
	}

	var contents []Term

	for _, used := range uses.all {
		if !known[used.name] {
			known[used.name] = true
			contents = append(contents, used.content)
		}
	}

	return contents
}

// written is the text of a term in which every definition stands once.
func written(current Term) string {
	if current.uses == nil {
		return current.Text
	}

	writing := sharing{named: map[string]bool{}, opening: strings.Builder{}, read: nil}
	content := writing.part(current.Text, current.uses)

	return writing.opening.String() + content + strings.Repeat(settings.CloseParenthesis, len(writing.named))
}

// writtenWithin writes formulas, each with its own definitions, and stops when their
// texts are longer than the limit together.
func writtenWithin(formulas []Term, limit int) ([]string, bool) {
	texts, length := make([]string, len(formulas)), settings.EmptyLength
	for index, formula := range formulas {
		texts[index] = written(formula)

		length += len(texts[index])
		if length > limit {
			return texts, false
		}
	}

	return texts, true
}

func (writing *sharing) part(text string, uses *definitions) string {
	if !strings.Contains(text, settings.SharedNamePrefix) {
		return text
	}

	parts := listParts(text)
	if len(parts) == settings.EmptyLength {
		return writing.symbol(text, uses)
	}

	level := len(writing.read)

	writing.read = append(writing.read, nil)
	for _, argument := range parts[settings.FirstElement+singleTerm:] {
		content := writing.part(argument, uses)
		writing.read[level] = append(writing.read[level], content)
	}

	arguments := writing.read[level]
	writing.read = writing.read[:level]

	return settings.OpenParenthesis + parts[settings.FirstElement] + settings.Space +
		strings.Join(arguments, settings.Space) + settings.CloseParenthesis
}

// symbol names a definition where the formula needs it for the first time.
func (writing *sharing) symbol(text string, uses *definitions) string {
	used := uses.find(text)
	if used == nil || writing.named[text] {
		return text
	}

	writing.nameRead()
	writing.name(text, writing.part(used.content.Text, used.content.uses))

	return text
}

// nameRead names every part that was read and has no name yet.
func (writing *sharing) nameRead() {
	for _, arguments := range writing.read {
		for index, argument := range arguments {
			if !writing.named[argument] {
				arguments[index] = settings.PriorNamePrefix + strconv.Itoa(len(writing.named))
				writing.name(arguments[index], argument)
			}
		}
	}
}

func (writing *sharing) name(name, content string) {
	writing.named[name] = true
	writing.opening.WriteString("(let ((" + name + settings.Space + content + ")) ")
}

// opened is the term without a name of its own: its text when the term is a
// definition.
func opened(current Term) Term {
	if used := current.uses.find(current.Text); used != nil {
		return used.content
	}

	return current
}

// substitution replaces constants in terms; a definition that names one is
// replaced by the definition of its new text.
type substitution struct {
	replacements map[string]Term
	replaced     map[string]Term
}

func (current *substitution) apply(original Term) Term {
	var uses *definitions

	text := scanSymbols(original.Text, func(symbol string) string {
		replacement, found := current.replacements[symbol]
		if used := original.uses.find(symbol); used != nil {
			replacement, found = current.definition(used), true
		}

		if !found {
			return symbol
		}

		uses = uses.joined(replacement.uses)

		return replacement.Text
	})

	return namedParts(termWith(text, original.Sort, uses))
}

func (current *substitution) definition(used *definition) Term {
	if known, found := current.replaced[used.name]; found {
		return known
	}

	result := current.apply(used.content)
	current.replaced[used.name] = result

	return result
}

// replacingTerm puts one term in place of another one.
type replacingTerm struct {
	known                 map[string]Term
	replaced, replacement Term
}

func (current *replacingTerm) apply(original Term) Term {
	uses := current.replacement.uses

	kept := strings.Split(original.Text, current.replaced.Text)
	for index, text := range kept {
		kept[index] = scanSymbols(text, func(symbol string) string {
			if used := original.uses.find(symbol); used != nil {
				result := current.definition(used)
				uses = uses.joined(result.uses)

				return result.Text
			}

			return symbol
		})
	}

	return namedParts(termWith(strings.Join(kept, current.replacement.Text), original.Sort, uses))
}

func (current *replacingTerm) definition(used *definition) Term {
	if known, found := current.known[used.name]; found {
		return known
	}

	result := current.apply(used.content)
	current.known[used.name] = result

	return result
}
