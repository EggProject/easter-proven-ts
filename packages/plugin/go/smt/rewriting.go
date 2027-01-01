package smt

import (
	"strings"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// rewriting replaces parts of terms, from the inside out.
type rewriting struct {
	// replace is the term that stands for a list, given by its head and its arguments, or nil
	// when the list stays.
	replace func(parts []string, uses *definitions) *Term
	// replaced are the terms of the definitions by their names.
	replaced map[string]Term
}

func (rewriter *rewriting) apply(original Term) Term {
	if used := original.uses.find(original.Text); used != nil {
		return rewriter.definition(used)
	}

	parts := listParts(original.Text)
	if len(parts) == settings.EmptyLength {
		return original
	}

	var uses *definitions

	for index, part := range parts {
		replacement := rewriter.apply(termWith(part, original.Sort, original.uses))
		parts[index] = replacement.Text
		uses = uses.joined(replacement.uses)
	}

	if replacement := rewriter.replace(parts, uses); replacement != nil {
		return *replacement
	}

	text := settings.OpenParenthesis + strings.Join(parts, settings.Space) + settings.CloseParenthesis

	return namedParts(termWith(text, original.Sort, uses))
}

func (rewriter *rewriting) definition(used *definition) Term {
	if known, found := rewriter.replaced[used.name]; found {
		return known
	}

	result := rewriter.apply(used.content)
	rewriter.replaced[used.name] = result

	return result
}

func (rewriter *rewriting) applyAll(originals []Term) []Term {
	results := make([]Term, len(originals))
	for index, original := range originals {
		results[index] = rewriter.apply(original)
	}

	return results
}
