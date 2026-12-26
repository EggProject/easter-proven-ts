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

// definitions are the definitions a text names, each once. A term holds a
// pointer to them, so that a term without any stays small.
type definitions struct{ all []*definition }

// sharedPrefix starts the name of a definition.
const sharedPrefix = "shared"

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
		name:    sharedPrefix + hex.EncodeToString(sum[:settings.SharedNameHashBytes]),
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

	result := &definitions{all: slices.Clone(uses.all)}

	for _, candidate := range added.all {
		if uses.find(candidate.name) == nil {
			result.all = append(result.all, candidate)
		}
	}

	return result
}

func (uses *definitions) find(name string) *definition {
	if uses == nil {
		return nil
	}

	index := slices.IndexFunc(uses.all, func(current *definition) bool { return current.name == name })
	if index < settings.FirstElement {
		return nil
	}

	return uses.all[index]
}

func distinct(symbols []string) []string {
	seen := map[string]bool{}

	return slices.DeleteFunc(symbols, func(symbol string) bool {
		known := seen[symbol]
		seen[symbol] = true

		return known
	})
}

// priorPrefix starts the name of a part that stands before a definition.
const priorPrefix = "prior"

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

// written is the text of a term in which every definition stands once.
func written(current Term) string {
	if current.uses == nil {
		return current.Text
	}

	writing := sharing{named: map[string]bool{}, opening: strings.Builder{}, read: nil}
	content := writing.part(current.Text, current.uses)

	return writing.opening.String() + content + strings.Repeat(settings.CloseParenthesis, len(writing.named))
}

func (writing *sharing) part(text string, uses *definitions) string {
	if !strings.Contains(text, sharedPrefix) {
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
				arguments[index] = priorPrefix + strconv.Itoa(len(writing.named))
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
