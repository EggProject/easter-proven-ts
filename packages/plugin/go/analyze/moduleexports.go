package analyze

import (
	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// exported records, for the top level of a file, that other files reach what
// a statement gives them: a variable, or what a function or a class captures.
func (reader *groupReader) exported(node *shimast.Node) {
	if reader.scope.Kind != shimast.KindSourceFile {
		return
	}

	switch node.Kind {
	case shimast.KindExportAssignment:
		reachable(reader.groupOf(node.Expression()))
	case shimast.KindExportDeclaration:
		reader.exportedNames(node)
	case shimast.KindFunctionDeclaration, shimast.KindClassDeclaration, shimast.KindVariableStatement:
		if isNamedElsewhere(node, reader.scope) {
			reader.exportedDeclaration(node)
		}
	default:
	}
}

// isNamedElsewhere reports whether other files can name a declaration: it is
// exported, or it stands at the top level of a file that is no module, whose
// names are global.
func isNamedElsewhere(declaration, file *shimast.Node) bool {
	return declaration.ModifierFlags()&shimast.ModifierFlagsExport != noFlags ||
		declaration.Parent == file && file.AsSourceFile().ExternalModuleIndicator == nil
}

func (reader *groupReader) exportedDeclaration(node *shimast.Node) {
	if node.Kind != shimast.KindVariableStatement {
		captured := newValueGroup()
		reader.joinCaptured(captured, node)
		reachable(captured)

		return
	}

	for _, name := range declaredNames(node) {
		reachable(reader.symbolGroup(reader.symbolOf(name)))
	}
}

// exportedNames handles export { first, second }.
func (reader *groupReader) exportedNames(node *shimast.Node) {
	export := node.AsExportDeclaration()
	if export.ModuleSpecifier != nil || export.ExportClause == nil ||
		export.ExportClause.Kind != shimast.KindNamedExports {
		return
	}

	for _, specifier := range export.ExportClause.Elements() {
		reachable(reader.symbolGroup(reader.symbolOf(specifier.PropertyNameOrName())))
	}
}

func reachable(group *valueGroup) {
	if group != nil {
		group.hold()
	}
}

// exportedNames are the names of the variables that other files can name,
// when the scope is a file.
func exportedNames(scope *shimast.Node) []string {
	if scope == nil || scope.Kind != shimast.KindSourceFile {
		return nil
	}

	var names []string

	for _, statement := range exportedStatements(scope.AsSourceFile().Statements.Nodes) {
		if statement.Kind == shimast.KindVariableStatement && isNamedElsewhere(statement, scope) {
			names = append(names, textsOf(declaredNames(statement))...)
		}
	}

	return names
}

func textsOf(names []*shimast.Node) []string {
	texts := make([]string, settings.EmptyLength, len(names))
	for _, name := range names {
		texts = append(texts, name.Text())
	}

	return texts
}

// declaredNames are the names a variable statement declares.
func declaredNames(statement *shimast.Node) []*shimast.Node {
	declarations := statement.AsVariableStatement().DeclarationList.AsVariableDeclarationList().Declarations.Nodes
	names := make([]*shimast.Node, settings.EmptyLength, len(declarations))

	for _, declaration := range declarations {
		names = append(names, boundNames(declaration.Name())...)
	}

	return names
}
