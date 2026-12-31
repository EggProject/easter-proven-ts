package analyze

import (
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimcompiler "github.com/microsoft/typescript-go/shim/compiler"
	shimtspath "github.com/microsoft/typescript-go/shim/tspath"
	"github.com/samchon/ttsc/packages/ttsc/driver"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// moduleSpecifiers returns the names of all modules a file imports: those in
// its text, and those of the imports TypeScript adds itself for JSX
// ("jsxImportSource") and for its helpers ("importHelpers"). The added ones have
// no place in the text (importPlace). One more that TypeScript adds is not here,
// because the program does not resolve it: findCreateElement. The last one,
// createRequire for "import x = require()" in an ES module, comes from a module
// that is a part of Node.js.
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
	// path is where TypeScript found the file (foundPath).
	path shimtspath.RootedFilePath
	// isOther says that a tool imports the specifier in place of the one for which TypeScript
	// found the file.
	isOther bool
}

// findModule returns what TypeScript finds for a module specifier in a file.
func findModule(program *driver.Program, file *shimast.SourceFile, specifier *shimast.Node) foundModule {
	found := foundModule{file: nil, specifier: specifier.Text(), name: "", path: "", isOther: false}

	resolved := program.TSProgram.GetResolvedModuleFromModuleSpecifier(file, specifier)
	if resolved != nil && resolved.IsResolved() {
		found.name = resolved.ResolvedFileName
		found.path = foundPath(resolved.OriginalPath, resolved.ResolvedFileName)
		found.file = program.TSProgram.GetSourceFileForResolvedModule(resolved)
	}

	return found
}

// findCreateElement returns the first element of a file for which TypeScript
// calls createElement in place of the runtime of JSX, and the module from which
// it imports this function: the one that "jsxImportSource" names, without
// "/jsx-runtime". It returns nil when the file has no such element.
func findCreateElement(program *driver.Program, file *shimast.SourceFile) (*shimast.Node, foundModule) {
	found := foundModule{file: nil, specifier: "", name: "", path: "", isOther: false}

	_, runtime := program.TSProgram.GetJSXRuntimeImportSpecifier(file.PathKey())
	if runtime == nil {
		return nil, found
	}

	element := firstNode(file.AsNode(), hasKeyAfterSpread)
	if element == nil {
		return nil, found
	}

	found.specifier = runtime.Text()[:strings.LastIndex(runtime.Text(), "/")]

	mode := program.TSProgram.GetModeForUsageLocation(file, runtime)

	resolved := shimcompiler.ResolveModuleName(program.TSProgram, found.specifier, file.FileName(), mode)
	if resolved.IsResolved() {
		found.name = resolved.ResolvedFileName
		found.path = foundPath(resolved.OriginalPath, resolved.ResolvedFileName)
		found.file = program.TSProgram.GetSourceFileForResolvedModule(resolved)
	}

	return element, found
}

// hasKeyAfterSpread reports whether a node is the start of a JSX element with a
// key after a spread, such as <p {...more} key="a">. A spread of an object
// literal counts only when the literal has a spread itself. This is
// hasKeyAfterPropsSpread in transformers/jsxtransforms/jsx.go of TypeScript.
func hasKeyAfterSpread(node *shimast.Node) bool {
	if node.Kind != shimast.KindJsxOpeningElement && node.Kind != shimast.KindJsxSelfClosingElement {
		return false
	}

	attributes := node.Attributes().Properties()
	spread := slices.IndexFunc(attributes, spreadsUnknownNames)

	return spread >= settings.FirstElement && slices.ContainsFunc(attributes[spread:], isKey)
}

// spreadsUnknownNames reports whether a JSX attribute spreads more than an
// object literal whose names all stand in it.
func spreadsUnknownNames(attribute *shimast.Node) bool {
	return attribute.Kind == shimast.KindJsxSpreadAttribute &&
		(attribute.Expression().Kind != shimast.KindObjectLiteralExpression ||
			slices.ContainsFunc(attribute.Expression().Properties(), func(property *shimast.Node) bool {
				return property.Kind == shimast.KindSpreadAssignment
			}))
}

// isKey reports whether a JSX attribute is key.
func isKey(attribute *shimast.Node) bool {
	return attribute.Kind == shimast.KindJsxAttribute &&
		attribute.Name().Kind == shimast.KindIdentifier && attribute.Name().Text() == "key"
}

// importPlace returns the node at which an error of an import is reported, or
// nil when TypeScript does not add the import after all: the runtime of JSX to
// a file without JSX.
func importPlace(program *driver.Program, file *shimast.SourceFile, specifier *shimast.Node) *shimast.Node {
	if _, runtime := program.TSProgram.GetJSXRuntimeImportSpecifier(file.PathKey()); specifier == runtime {
		return firstNode(file.AsNode(), isJSX)
	}

	if specifier == program.TSProgram.GetImportHelpersImportSpecifier(file.PathKey()) {
		return firstStatement(file)
	}

	return specifier
}

// isJSX reports whether a node is a JSX element or fragment.
func isJSX(node *shimast.Node) bool {
	return node.Kind == shimast.KindJsxElement || node.Kind == shimast.KindJsxSelfClosingElement ||
		node.Kind == shimast.KindJsxFragment
}

// firstNode returns the first node for which matches is true, in a node and
// everything below it, or nil. It leaves out every type, also one in a comment of
// JSDoc, because a type does not run.
func firstNode(node *shimast.Node, matches func(node *shimast.Node) bool) *shimast.Node {
	switch {
	case isTypeNode(node):
		return nil
	case matches(node):
		return node
	default:
	}

	var first *shimast.Node

	node.ForEachChild(func(child *shimast.Node) bool {
		first = firstNode(child, matches)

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
