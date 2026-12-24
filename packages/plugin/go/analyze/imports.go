package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimtspath "github.com/microsoft/typescript-go/shim/tspath"
	"github.com/samchon/ttsc/packages/ttsc/driver"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// moduleSpecifiers returns the names of all modules a file imports: those in
// its text, and those of the imports TypeScript adds itself for JSX
// ("jsxImportSource") and for its helpers ("importHelpers"). The added ones have
// no place in the text (importPlace).
func moduleSpecifiers(program *driver.Program, file *shimast.SourceFile) []*shimast.Node {
	specifiers := file.Imports()

	_, runtime := program.TSProgram.GetJSXRuntimeImportSpecifier(file.PathKey())
	for _, added := range []*shimast.Node{runtime, program.TSProgram.GetImportHelpersImportSpecifier(file.PathKey())} {
		if added != nil {
			specifiers = append(slices.Clip(specifiers), added)
		}
	}

	return specifiers
}

// foundModule is what TypeScript finds for a module specifier.
type foundModule struct {
	// file is the file when it is in the program.
	file *shimast.SourceFile
	// specifier is the text of the module specifier.
	specifier string
	// name is the name of the file. Without a name TypeScript found none.
	name shimtspath.RootedFilePath
}

// findModule returns what TypeScript finds for a module specifier in a file.
func findModule(program *driver.Program, file *shimast.SourceFile, specifier *shimast.Node) foundModule {
	found := foundModule{file: nil, specifier: specifier.Text(), name: ""}

	resolved := program.TSProgram.GetResolvedModuleFromModuleSpecifier(file, specifier)
	if resolved != nil && resolved.IsResolved() {
		found.name = resolved.ResolvedFileName
		found.file = program.TSProgram.GetSourceFileForResolvedModule(resolved)
	}

	return found
}

// importPlace returns the node at which an error of an import is reported, or
// nil when TypeScript does not add the import after all: the runtime of JSX to
// a file without JSX.
func importPlace(program *driver.Program, file *shimast.SourceFile, specifier *shimast.Node) *shimast.Node {
	if _, runtime := program.TSProgram.GetJSXRuntimeImportSpecifier(file.PathKey()); specifier == runtime {
		return firstJSX(file.AsNode())
	}

	if specifier == program.TSProgram.GetImportHelpersImportSpecifier(file.PathKey()) {
		return firstStatement(file)
	}

	return specifier
}

// firstJSX returns the first JSX element or fragment in a node, or nil.
func firstJSX(node *shimast.Node) *shimast.Node {
	if node.Kind == shimast.KindJsxElement || node.Kind == shimast.KindJsxSelfClosingElement ||
		node.Kind == shimast.KindJsxFragment {
		return node
	}

	var first *shimast.Node

	node.ForEachChild(func(child *shimast.Node) bool {
		first = firstJSX(child)

		return first != nil
	})

	return first
}

// firstStatement returns the first statement of a file, or the file itself
// when it has none.
func firstStatement(file *shimast.SourceFile) *shimast.Node {
	if len(file.Statements.Nodes) == settings.EmptyLength {
		return file.AsNode()
	}

	return file.Statements.Nodes[settings.FirstElement]
}
