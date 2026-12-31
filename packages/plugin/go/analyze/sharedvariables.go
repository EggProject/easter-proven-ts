package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// A variable that a namespace exports is a field of the object that the namespace is, and a
// variable of a script is a field of globalThis (ECMAScript, CreateGlobalVarBinding). So code
// can write it without its name alone: Prices.lowest = -1.

// fieldVariables are the variables that code writes as a field.
type fieldVariables struct {
	// written has the declarations of the variables that a write names.
	written map[*shimast.Node]bool
	// taken has the namespaces that code uses as an object, so that each of their fields can be
	// written under another type.
	taken map[*shimast.Symbol]bool
	// takesGlobal is set when code uses globalThis as an object.
	takesGlobal bool
}

func (analyzer *Analyzer) variablesWrittenAsFields() *fieldVariables {
	if analyzer.fieldVariables == nil {
		analyzer.fieldVariables = &fieldVariables{
			written: map[*shimast.Node]bool{}, taken: map[*shimast.Symbol]bool{}, takesGlobal: false,
		}

		for _, file := range analyzer.program.SourceFiles() {
			if analyzer.isProjectFile(file) {
				visitAll(file.AsNode(), analyzer.addFieldVariable)
			}
		}
	}

	return analyzer.fieldVariables
}

func (analyzer *Analyzer) addFieldVariable(node *shimast.Node) {
	switch {
	case isMemberAccess(node) && isWrittenPlace(node):
		analyzer.addWrittenField(node)
	case node.Kind == shimast.KindIdentifier && !isDeclarationName(node):
		analyzer.addTaken(node)
	case node.Kind == shimast.KindThisKeyword && functionAround(node) == nil:
		// At the top level of a script this is globalThis.
		analyzer.fieldVariables.takesGlobal = true
	default:
	}
}

// addWrittenField records the declaration of the member that a write names.
func (analyzer *Analyzer) addWrittenField(access *shimast.Node) {
	name, known := analyzer.accessedName(access)
	owner := analyzer.checker.GetTypeAtLocation(access.Expression())

	if !known || owner == nil {
		return
	}

	written := analyzer.checker.GetPropertyOfType(owner, name)
	if written != nil && written.ValueDeclaration() != nil {
		analyzer.fieldVariables.written[written.ValueDeclaration()] = true
	}
}

// addTaken records a name that stands for the object of a namespace, and not for a member of it.
func (analyzer *Analyzer) addTaken(name *shimast.Node) {
	if name.Parent != nil && (isTypeNode(name.Parent) || name.Parent.Kind == shimast.KindQualifiedName) ||
		analyzer.isOnlyNamed(name) {
		return
	}

	named := analyzer.withoutAlias(analyzer.checker.GetSymbolAtLocation(name))

	switch {
	case slices.Contains(globalObjects(), name.Text()) && analyzer.isLibraryName(name):
		analyzer.fieldVariables.takesGlobal = true
	case named != nil && named.Flags()&shimast.SymbolFlagsValueModule != noFlags:
		analyzer.fieldVariables.taken[named] = true
	default:
	}
}

// isOnlyNamed reports whether a name of a namespace declares, imports or exports it, or stands
// before the member of it that is read or written.
func (analyzer *Analyzer) isOnlyNamed(name *shimast.Node) bool {
	object := name
	if name.Parent.Kind == shimast.KindPropertyAccessExpression && name.Parent.Name() == name {
		object = name.Parent
	}

	child := outside(object)

	parent := child.Parent
	if parent == nil {
		return true
	}

	if isMemberAccess(parent) && parent.Expression() == child {
		_, known := analyzer.accessedName(parent)

		return known
	}

	return slices.Contains([]shimast.Kind{
		shimast.KindModuleDeclaration, shimast.KindImportSpecifier, shimast.KindExportSpecifier,
		shimast.KindImportClause, shimast.KindNamespaceImport, shimast.KindNamespaceExport,
		shimast.KindImportEqualsDeclaration,
	}, parent.Kind)
}

// isTaken reports whether code uses the object that has a variable as a field, or an object
// around it.
func (variables *fieldVariables) isTaken(declaration *shimast.Node, isGlobal bool) bool {
	for around := declaration.Parent; around != nil; around = around.Parent {
		if (around.Kind == shimast.KindModuleDeclaration || around.Kind == shimast.KindSourceFile) &&
			around.Symbol() != nil && variables.taken[around.Symbol()] {
			return true
		}
	}

	return isGlobal && variables.takesGlobal
}

// readAsField is the value of a variable that code writes as a field of its namespace or of
// globalThis, or false for every other variable. When every such write names the variable, it
// has the obligations of the declared type, so each value that the variable holds has that type.
func (prover *prover) readAsField(identifier *shimast.Node, symbol *shimast.Symbol) (value, bool) {
	declaration := variableAsField(symbol)
	if declaration == nil {
		return unknownValue(), false
	}

	statement := declaration.Parent.Parent
	variables := prover.analyzer.variablesWrittenAsFields()
	isTaken := variables.isTaken(declaration, statement.Parent.Kind == shimast.KindSourceFile)

	if !isTaken && !variables.written[declaration] {
		return unknownValue(), false
	}

	declared := prover.declaredOf(symbol)
	if !isTaken && declared != nil && declared.kind == shapeScalar && declaration.Initializer() != nil {
		fresh, facts := prover.freshValue(declared, identifier.Text(), identifier)
		prover.assume(facts, identifier.Text()+": the type of the variable")

		return fresh, true
	}

	return prover.opaqueOf(identifier, identifier.Text()+" (written as a field of its namespace)"), true
}

// isFieldOfOther reports whether a variable statement stands in a namespace that exports it, or
// at the top level of a script.
func isFieldOfOther(statement *shimast.Node) bool {
	switch statement.Parent.Kind {
	case shimast.KindModuleBlock:
		return statement.ModifierFlags()&shimast.ModifierFlagsExport != noFlags || isAmbient(statement)
	case shimast.KindSourceFile:
		return statement.Parent.AsSourceFile().ExternalModuleIndicator == nil
	default:
		return false
	}
}

// exportedStatements are the statements of a file and of the namespaces in it.
func exportedStatements(statements []*shimast.Node) []*shimast.Node {
	all := make([]*shimast.Node, settings.EmptyLength, len(statements))

	for _, statement := range statements {
		if statement.Kind != shimast.KindModuleDeclaration {
			all = append(all, statement)

			continue
		}

		if block := namespaceBlock(statement); block != nil {
			all = append(all, exportedStatements(block.AsModuleBlock().Statements.Nodes)...)
		}
	}

	return all
}

// namespaceBlock is the block of a namespace, also of Shop.Prices, or nil.
func namespaceBlock(namespace *shimast.Node) *shimast.Node {
	body := namespace.AsModuleDeclaration().Body
	for body != nil && body.Kind == shimast.KindModuleDeclaration {
		body = body.AsModuleDeclaration().Body
	}

	return body
}

// variableAsField is the declaration of a variable that a namespace or globalThis has as a
// field, or nil.
func variableAsField(symbol *shimast.Symbol) *shimast.Node {
	if symbol == nil || symbol.ValueDeclaration() == nil ||
		symbol.ValueDeclaration().Kind != shimast.KindVariableDeclaration || isConstant(symbol) {
		return nil
	}

	statement := symbol.ValueDeclaration().Parent.Parent
	if statement.Kind != shimast.KindVariableStatement || !isFieldOfOther(statement) {
		return nil
	}

	return symbol.ValueDeclaration()
}
