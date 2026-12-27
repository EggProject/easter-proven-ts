package analyze

import (
	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/diagnostic"
)

const (
	globalObjectName = "globalThis"
	// globalObject starts the name of every built-in object in the generated
	// code. The module can have a class or an import with the name Map, and that
	// does not hide the built-in one here.
	globalObject = globalObjectName + "."
)

// checkGlobalObject reports a CP200 for a file that gives the name globalThis
// another value: the checks at run time would read the built-in objects from it.
func (analyzer *Analyzer) checkGlobalObject(file *shimast.SourceFile) {
	for _, name := range analyzer.identifiersOf(file)[globalObjectName] {
		if name.Parent.Name() != name || !declaresVariable(name.Parent) ||
			enclosingFunction(name.Parent.Parent) != nil {
			continue
		}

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
}

// declaresVariable reports whether a declaration gives a name a value that code
// can read under it, unlike a field or a type.
func declaresVariable(declaration *shimast.Node) bool {
	switch declaration.Kind {
	case shimast.KindVariableDeclaration, shimast.KindBindingElement, shimast.KindFunctionDeclaration,
		shimast.KindClassDeclaration, shimast.KindEnumDeclaration, shimast.KindModuleDeclaration,
		shimast.KindImportSpecifier, shimast.KindImportClause, shimast.KindNamespaceImport,
		shimast.KindImportEqualsDeclaration:
		return true
	default:
		return false
	}
}
