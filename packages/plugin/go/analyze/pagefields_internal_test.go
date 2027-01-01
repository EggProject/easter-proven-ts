package analyze

import (
	"maps"
	"slices"
	"strings"
	"testing"

	shimast "github.com/microsoft/typescript-go/shim/ast"
)

// unlistedFields names the fields of a page that are in no list.
const unlistedFields = "fields-in-no-list.txt"

// TestEveryFieldOfAPageIsListed compares the lists of the fields with the declarations: a listed
// name that nothing declares is never found, and a field that is in neither list has no reason
// why a write to it stays undecided.
func TestEveryFieldOfAPageIsListed(test *testing.T) {
	test.Parallel()

	declared, listed, unlisted := declaredFields(test), fieldsOfPage(), unlistedNames(test, unlistedFields)

	expectDeclared(test, declared, maps.Keys(listed))
	expectDeclared(test, declared, maps.Keys(unlisted))

	uniform := map[string]bool{}

	for _, name := range slices.Sorted(maps.Keys(declared)) {
		owner, _, _ := strings.Cut(name, memberSeparator)
		_, isUniform := uniformInterfaces()[owner]
		_, isListed := listed[name]

		if isUniform {
			uniform[owner] = true
		} else if isListed == unlisted[name] {
			test.Errorf("%s stands in both lists or in none: %t", name, isListed)
		}
	}

	if len(uniform) != len(uniformInterfaces()) {
		test.Errorf("only %v of the interfaces with one rule have a field that a program can write", uniform)
	}
}

// TestEveryFieldHasItsPlaceInAStandard verifies that each field names one clause of a standard.
func TestEveryFieldHasItsPlaceInAStandard(test *testing.T) {
	test.Parallel()

	for name, fields := range fieldsOfPage() {
		_, field, _ := strings.Cut(name, memberSeparator)

		clause := fields.clauseOf(field)
		if !strings.HasPrefix(clause, "https://") || strings.Count(clause, "#") != singleArgument {
			test.Errorf("%s has no clause: %s", name, clause)
		}
	}
}

// declaredFields are the fields of the objects of a page that a program can write, without those
// that hold a listener.
func declaredFields(test *testing.T) map[string]bool {
	test.Helper()

	bases, fields := map[string][]string{}, map[string][]string{}

	var made []string

	for _, declaration := range pageInterfaces(test) {
		owner := declaration.Name().Text()
		bases[owner] = append(bases[owner], namesOfBases(declaration)...)
		fields[owner] = append(fields[owner], fieldsIn(declaration)...)

		if isMadeByPlatform(declaration.Symbol()) {
			made = append(made, owner)
		}
	}

	declared := map[string]bool{}
	for _, owner := range made {
		addFields(owner, bases, fields, declared)
	}

	return declared
}

// fieldsIn are the fields of an interface that a program can write, without those of listeners.
func fieldsIn(declaration *shimast.Node) []string {
	var fields []string

	for _, member := range declaration.Members() {
		if name := member.Symbol().Name(); isWritable(member) && !isHandlerName(name) {
			fields = append(fields, declaration.Name().Text()+memberSeparator+name)
		}
	}

	return fields
}

// pageInterfaces are the interfaces that the library declares for a page.
func pageInterfaces(test *testing.T) []*shimast.Node {
	test.Helper()

	var declarations []*shimast.Node

	for _, file := range libraryFiles(test) {
		if strings.HasPrefix(baseName(file), pageLibrary) {
			declarations = append(declarations, slices.DeleteFunc(
				slices.Clone(file.Statements.Nodes), func(statement *shimast.Node) bool {
					return statement.Kind != shimast.KindInterfaceDeclaration
				},
			)...)
		}
	}

	return declarations
}

// addFields adds the fields of an interface and of those that it extends.
func addFields(owner string, bases, fields map[string][]string, declared map[string]bool) {
	for _, field := range fields[owner] {
		declared[field] = true
	}

	for _, base := range bases[owner] {
		addFields(base, bases, fields, declared)
	}
}

// namesOfBases are the names of the interfaces that one extends.
func namesOfBases(declaration *shimast.Node) []string {
	var names []string

	clauses := declaration.AsInterfaceDeclaration().HeritageClauses
	if clauses == nil {
		return nil
	}

	for _, clause := range clauses.Nodes {
		for _, base := range clause.AsHeritageClause().Types.Nodes {
			name, _, _ := strings.Cut(nodeText(sourceFileOf(base), base), "<")
			names = append(names, name)
		}
	}

	return names
}

// isWritable reports whether a member is a field that a program can write.
func isWritable(member *shimast.Node) bool {
	return member.Kind == shimast.KindSetAccessor || member.Kind == shimast.KindPropertySignature &&
		member.ModifierFlags()&shimast.ModifierFlagsReadonly == noFlags
}
