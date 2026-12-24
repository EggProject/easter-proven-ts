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
// when the program also has the same name in another spelling. TypeScript takes
// the two spellings for two fields, each with its own type, and the program that
// runs has one field. While every name has one spelling, the fields of
// TypeScript are those of JavaScript.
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

// visitFieldNames calls visit for every name of a field in the files whose text
// contains part. A package counts too, because the prover reads the fields that a
// function of it returns.
func (analyzer *Analyzer) visitFieldNames(part string, visit func(name *shimast.Node)) {
	var walk func(node *shimast.Node) bool

	walk = func(node *shimast.Node) bool {
		if name := namedField(node); name != nil {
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

// namedField is the name of the field that node declares, writes or reads, or
// nil. The name of a variable or of a function counts too: it is no field, and
// the search only has to find every field.
func namedField(node *shimast.Node) *shimast.Node {
	name := node.Name()

	switch node.Kind {
	case shimast.KindElementAccessExpression:
		name = node.AsElementAccessExpression().ArgumentExpression
	case shimast.KindBindingElement:
		if property := node.AsBindingElement().PropertyName; property != nil {
			name = property
		}
	default:
	}

	if name != nil && name.Kind == shimast.KindComputedPropertyName {
		name = name.Expression()
	}

	if name == nil {
		return nil
	}

	name = skipOuter(name)
	switch name.Kind {
	case shimast.KindIdentifier, shimast.KindStringLiteral, shimast.KindNoSubstitutionTemplateLiteral:
		return name
	default:
		return nil
	}
}

// reportFieldName reports a CP200 for a field name that the program also spells
// as other.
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
		Condition:  "one field for each name",
		Hypotheses: nil,
		Reason: fmt.Sprintf(
			"the program also has the field name %s: TypeScript takes the two for different fields, "+
				"but at run time they are one field, %s",
			other, nameText(name),
		),
		Candidate:  "",
		Suggestion: "write the name without a line break between the halves of its character, as in the other places",
	})
}
