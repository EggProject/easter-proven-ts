package analyze

import (
	"fmt"
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimstringutil "github.com/microsoft/typescript-go/shim/stringutil"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/diagnostic"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// unicodeEscape starts every escape that can give half of a surrogate pair.
const unicodeEscape = `\u`

// nameText is the text of a property name when the program runs. TypeScript
// keeps the halves of a surrogate pair apart when a line continuation stands
// between them, and JavaScript reads the name with the whole character, so they
// are combined.
func nameText(name *shimast.Node) string {
	return shimstringutil.CombineSurrogatePairs(name.Text())
}

// checkFieldNames reports a CP200 for a field name with a split surrogate pair
// when the program also writes this name in another spelling. TypeScript takes
// the two spellings for two names, so that two fields have a type each, and
// JavaScript has one name and one field. While every name has one spelling, the
// fields of TypeScript are those of JavaScript.
//
// It compares every name and every text that spelledName finds in the files that mayRead
// allows, because the type of a key can give a name that stands anywhere: a type argument, a
// constant, the keys of a mapped type, a type that an alias names.
func (analyzer *Analyzer) checkFieldNames() {
	split := analyzer.splitFieldNames()
	if len(split) == settings.EmptyLength {
		return
	}

	spellings := analyzer.spellingsOf(split)

	for _, name := range split {
		known := spellings[nameText(name)]

		other := slices.IndexFunc(known, func(spelling string) bool { return spelling != name.Text() })
		if other != notFound {
			analyzer.reportFieldName(name, known[other])
		}
	}
}

// splitFieldNames are the field names with a split surrogate pair.
func (analyzer *Analyzer) splitFieldNames() []*shimast.Node {
	var split []*shimast.Node

	analyzer.visitFieldNames(unicodeEscape, func(name *shimast.Node) {
		if nameText(name) != name.Text() {
			split = append(split, name)
		}
	})

	return split
}

// spellingsOf are the spellings of each of the names in the program, by the name
// when the program runs.
func (analyzer *Analyzer) spellingsOf(names []*shimast.Node) map[string][]string {
	spellings := map[string][]string{}
	for _, name := range names {
		spellings[nameText(name)] = nil
	}

	analyzer.visitFieldNames("", func(name *shimast.Node) {
		text := nameText(name)
		if known, found := spellings[text]; found && !slices.Contains(known, name.Text()) {
			spellings[text] = append(known, name.Text())
		}
	})

	return spellings
}

// visitFieldNames calls visit for every name that spelledName finds in the files
// that mayRead allows and whose text contains part. The files of packages count
// too, because the prover reads the fields that a function of a package returns.
func (analyzer *Analyzer) visitFieldNames(part string, visit func(name *shimast.Node)) {
	var walk func(node *shimast.Node) bool

	walk = func(node *shimast.Node) bool {
		if name := spelledName(node); name != nil {
			visit(name)
		}

		return node.ForEachChild(walk)
	}

	// All files of the program: SourceFiles leaves out the declaration files.
	for _, file := range analyzer.program.TSProgram.SourceFiles() {
		if strings.Contains(file.Text(), part) && analyzer.mayRead(file) {
			walk(file.AsNode())
		}
	}
}

// spelledName is node when it spells a name that can be the one of a field, or nil: an
// identifier, a string literal or a template without a substitution. The name of a variable
// and a text that is no key count too, although they are no field, so checkFieldNames also
// rejects a correct program in which only such a text is the other spelling. The value of a
// variable that is declared as a string does not count.
func spelledName(node *shimast.Node) *shimast.Node {
	switch node.Kind {
	case shimast.KindIdentifier:
		return node
	case shimast.KindStringLiteral, shimast.KindNoSubstitutionTemplateLiteral:
		if isValueOfString(node) {
			return nil
		}

		return node
	default:
		return nil
	}
}

// isValueOfString reports whether a text is the initial value of a variable, a parameter or a
// field that is declared as a string. The type of the variable is string then and not the text,
// so TypeScript takes no name of a field from it, and nameOfKey joins its halves.
func isValueOfString(text *shimast.Node) bool {
	holder := text.Parent
	for holder.Kind == shimast.KindParenthesizedExpression {
		text, holder = holder, holder.Parent
	}

	switch holder.Kind {
	case shimast.KindVariableDeclaration, shimast.KindParameter, shimast.KindPropertyDeclaration:
		return holder.Initializer() == text && holder.Type() != nil && holder.Type().Kind == shimast.KindStringKeyword
	default:
		return false
	}
}

// reportFieldName reports a CP200 for a field name that the program also writes
// as other. The other name can be the one of a variable, so the reason speaks of
// names and not of two fields.
func (analyzer *Analyzer) reportFieldName(name *shimast.Node, other string) {
	file := sourceFileOf(name)

	function := moduleTopLevel
	if enclosing := enclosingFunction(name.Parent); enclosing != nil {
		function = functionName(enclosing)
	}

	analyzer.reportUnproven(file, name, &diagnostic.UnprovenReport{
		Location:   analyzer.location(file, name),
		Function:   function,
		Obligation: "field name " + name.Text(),
		Condition:  "one spelling for each name",
		Hypotheses: nil,
		Reason: fmt.Sprintf(
			"the program also writes this name as %s: TypeScript takes the two spellings for two names, "+
				"and JavaScript has one, %s",
			other, nameText(name),
		),
		Candidate:  "",
		Suggestion: "write the name without a line break between the two halves of a character",
	})
}
