package analyze

import (
	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/diagnostic"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

const (
	// globalObjectName names the object that holds every global value.
	globalObjectName = "globalThis"
	// globalObject starts the name of every built-in object in the generated
	// code. The module can have a class or an import with the name Map, and that
	// does not hide the built-in one here.
	globalObject = globalObjectName + "."
)

// checkGlobalObject reports a CP200 for a file that gives the name globalThis
// another value: the checks at run time would read the built-in objects from it. A
// name inside of a function or a block hides nothing from the checks, which stand
// in the file itself.
func (analyzer *Analyzer) checkGlobalObject(file *shimast.SourceFile) {
	symbol := variableOfFile(file, globalObjectName)
	if symbol == nil {
		return
	}

	name := symbol.Declarations()[settings.FirstElement].Name()

	analyzer.reportUnproven(file, name, &diagnostic.UnprovenReport{
		Location:   analyzer.location(file, name),
		Function:   moduleTopLevel,
		Obligation: "name " + globalObjectName,
		Condition:  "the global object of JavaScript",
		Hypotheses: nil,
		Reason: "the checks at run time read the built-in objects from " + globalObjectName +
			", and the file gives this name another value",
		Candidate:  "",
		Suggestion: "give it another name",
	})
}

// variableOfFile is the value that a file declares or imports under a name for all
// of its code, or nil.
func variableOfFile(file *shimast.SourceFile, name string) *shimast.Symbol {
	const values = shimast.SymbolFlagsValue | shimast.SymbolFlagsExportValue | shimast.SymbolFlagsAlias

	if symbol := file.AsNode().Locals().Get(name); symbol != nil && symbol.Flags()&values != noFlags {
		if isImportedType(symbol) {
			return nil
		}

		return symbol
	}

	if file.AsNode().Symbol() == nil {
		return nil
	}

	// The compiler has export import name = ... only among the exports.
	if exported := file.AsNode().Symbol().Exports().Get(name); exported != nil &&
		exported.Declarations()[settings.FirstElement].Kind == shimast.KindImportEqualsDeclaration {
		return exported
	}

	return nil
}

// isImportedType reports whether a name is imported only as a type, so that it is no name in
// the JavaScript.
func isImportedType(symbol *shimast.Symbol) bool {
	for part := symbol.Declarations()[settings.FirstElement]; part != nil; part = part.Parent {
		switch part.Kind {
		case shimast.KindImportSpecifier, shimast.KindImportClause, shimast.KindImportEqualsDeclaration:
			if part.IsTypeOnly() {
				return true
			}
		case shimast.KindNamespaceImport, shimast.KindNamedImports:
		default:
			return false
		}
	}

	return false
}
