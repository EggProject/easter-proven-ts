package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// moduleNames says under which names the modules and the namespaces of the project give
// what they declare to other code.
type moduleNames struct {
	// exported is everything that a module exports, in whatever way: with a modifier, in
	// export { name }, as the default, with export * or again from another file. The
	// language has one list of these names for each module
	// (https://tc39.es/ecma262/multipage/ecmascript-language-scripts-and-modules.html#sec-getexportednames).
	exported map[*shimast.Symbol]bool
	// others are the further names of what is declared under one name: those of an import
	// and of an export that rename it.
	others map[*shimast.Symbol][]string
	// given are the members of a module or a namespace whose object is used as a value.
	// Code that has this object reaches them without naming them.
	given map[*shimast.Symbol]bool
}

// isVisibleOutside reports whether other code can name a declaration that the project does
// not show: it is exported under any name, it is a method without a private name, or its
// file is no module, so that its name is known everywhere. TypeScript lets another program
// call a method with the modifier private as list["add"](1). Every proof that depends on
// who can name a variable, a function or a class asks this function.
func (analyzer *Analyzer) isVisibleOutside(declaration *shimast.Node) bool {
	if declaration.Kind == shimast.KindMethodDeclaration {
		return declaration.Name().Kind != shimast.KindPrivateIdentifier
	}

	return hasExportModifier(declaration) || isGlobalName(declaration) ||
		analyzer.moduleNames().exported[declaration.Symbol()]
}

// hasExportModifier reports whether a declaration, or the statement of a variable, has the
// modifier export.
func hasExportModifier(declaration *shimast.Node) bool {
	return shimast.GetCombinedModifierFlags(declaration)&shimast.ModifierFlagsExport != noFlags
}

// declaresOrImports reports whether a name stands where its variable, function or class is
// declared or imported, and not where its value goes somewhere else. The names in
// export { name } and { name } look like declarations, but both give the value away.
func declaresOrImports(name *shimast.Node) bool {
	switch parent := name.Parent; parent.Kind {
	case shimast.KindShorthandPropertyAssignment, shimast.KindExportSpecifier:
		return false
	case shimast.KindImportSpecifier:
		return true
	default:
		return parent.Name() == name
	}
}

func (analyzer *Analyzer) moduleNames() *moduleNames {
	if analyzer.givenNames == nil {
		analyzer.givenNames = &moduleNames{
			exported: map[*shimast.Symbol]bool{}, others: map[*shimast.Symbol][]string{},
			given: map[*shimast.Symbol]bool{},
		}

		for _, file := range analyzer.program.SourceFiles() {
			if analyzer.isProjectFile(file) {
				analyzer.givenNames.inFile(analyzer, file)
			}
		}
	}

	return analyzer.givenNames
}

// inFile adds what a file exports, and the names that it gives to what it imports.
func (names *moduleNames) inFile(analyzer *Analyzer, file *shimast.SourceFile) {
	if module := file.AsNode().Symbol(); module != nil {
		for _, exported := range exportsOf(analyzer.checker, module) {
			target := analyzer.checker.SkipAlias(exported)
			names.exported[target] = true
			names.also(target, exported.Name())
		}
	}

	objects := map[string]bool{}

	names.inDeclarations(analyzer, file.AsNode(), objects)

	if len(objects) > settings.EmptyLength {
		names.inUses(analyzer, file.AsNode(), objects)
	}

	if analyzer.reachesLoadedModules(file) {
		names.givesEvery(analyzer, func(module *shimast.SourceFile) bool {
			return !analyzer.isECMAScriptModule(module)
		})
	}
}

// exportsOf are the exports of a module or a namespace, with the whole of export =.
func exportsOf(checker *shimchecker.Checker, module *shimast.Symbol) []*shimast.Symbol {
	exported := shimchecker.Checker_getExportsOfModule(checker, module)
	if whole := module.Exports().Get(exportEquals); whole != nil {
		exported = append(slices.Clone(exported), whole)
	}

	return exported
}

// also adds a further name, and the one of the declaration: the symbol of a function
// behind export default has the name default.
func (names *moduleNames) also(symbol *shimast.Symbol, name string) {
	texts := []string{name}

	if declaration := symbol.ValueDeclaration(); declaration != nil && declaration.Kind != shimast.KindSourceFile &&
		declaration.Name() != nil && declaration.Name().Kind == shimast.KindIdentifier {
		texts = append(texts, declaration.Name().Text())
	}

	for _, text := range texts {
		if text != symbol.Name() && !slices.Contains(names.others[symbol], text) {
			names.others[symbol] = append(names.others[symbol], text)
		}
	}
}

// inDeclarations adds the names that imports give, and collects in objects those that stand
// for a whole module or a namespace.
func (names *moduleNames) inDeclarations(analyzer *Analyzer, node *shimast.Node, objects map[string]bool) {
	switch node.Kind {
	case shimast.KindImportSpecifier, shimast.KindImportClause, shimast.KindNamespaceImport,
		shimast.KindImportEqualsDeclaration, shimast.KindModuleDeclaration:
		names.inDeclaration(analyzer, node.Name(), objects)
	case shimast.KindCallExpression:
		if node.Expression().Kind == shimast.KindImportKeyword {
			names.importsLater(analyzer, node)
		}
	case shimast.KindThisKeyword, shimast.KindIdentifier:
		if analyzer.namesOwnObject(node) && !analyzer.isECMAScriptModule(sourceFileOf(node)) {
			names.gives(analyzer, sourceFileOf(node).AsNode().Symbol())
		}
	default:
	}

	node.ForEachChild(func(part *shimast.Node) bool {
		names.inDeclarations(analyzer, part, objects)

		return false
	})
}

// inDeclaration adds the name that one import or namespace declares.
func (names *moduleNames) inDeclaration(analyzer *Analyzer, name *shimast.Node, objects map[string]bool) {
	if name == nil || name.Kind != shimast.KindIdentifier {
		return
	}

	symbol := analyzer.namedVariable(name)
	if symbol == nil {
		return
	}

	names.also(symbol, name.Text())

	if symbol.Flags()&shimast.SymbolFlagsValueModule != noFlags {
		objects[name.Text()] = true
	}
}

// importsLater handles import(name), which gives the object of a module: every module of
// the project when the name is not written there.
func (names *moduleNames) importsLater(analyzer *Analyzer, call *shimast.Node) {
	arguments := call.Arguments()
	if len(arguments) > settings.EmptyLength && isWrittenText(skipOuter(arguments[settings.FirstArgument])) {
		names.gives(analyzer, analyzer.checker.GetSymbolAtLocation(skipOuter(arguments[settings.FirstArgument])))

		return
	}

	names.givesEvery(analyzer, func(*shimast.SourceFile) bool { return true })
}

// givesEvery records that code has the object of every module of the project that is asked for.
func (names *moduleNames) givesEvery(analyzer *Analyzer, isAsked func(module *shimast.SourceFile) bool) {
	for _, file := range analyzer.program.SourceFiles() {
		if analyzer.isProjectFile(file) && isAsked(file) {
			names.gives(analyzer, file.AsNode().Symbol())
		}
	}
}

// gives records that code has the object of a module, unless there is no module.
func (names *moduleNames) gives(analyzer *Analyzer, module *shimast.Symbol) {
	if module == nil {
		return
	}

	for _, exported := range exportsOf(analyzer.checker, module) {
		target := analyzer.checker.SkipAlias(exported)
		if names.given[target] {
			continue
		}

		names.given[target] = true

		if target.Flags()&shimast.SymbolFlagsValueModule != noFlags {
			names.gives(analyzer, target)
		}
	}
}

// inUses looks at every use of a name that stands for a module or a namespace.
func (names *moduleNames) inUses(analyzer *Analyzer, node *shimast.Node, objects map[string]bool) {
	if isTypeNode(node) {
		return
	}

	if node.Kind == shimast.KindIdentifier && objects[node.Text()] && !isPartOfDeclaration(node) {
		names.isUsed(analyzer, node)
	}

	node.ForEachChild(func(part *shimast.Node) bool {
		names.inUses(analyzer, part, objects)

		return false
	})
}

// moduleBehind is the module or the namespace that a name stands for, or nil.
func (analyzer *Analyzer) moduleBehind(name *shimast.Node) *shimast.Symbol {
	symbol := analyzer.valueSymbol(name)
	if symbol == nil {
		return nil
	}

	if module := analyzer.checker.SkipAlias(symbol); module.Flags()&shimast.SymbolFlagsValueModule != noFlags {
		return module
	}

	return nil
}

// isPartOfDeclaration reports whether a name stands in an import, in an export or as the
// name of a namespace. An export of the object is found with the exports of the module.
func isPartOfDeclaration(name *shimast.Node) bool {
	switch name.Parent.Kind {
	case shimast.KindImportSpecifier, shimast.KindImportClause, shimast.KindNamespaceImport,
		shimast.KindNamespaceExport, shimast.KindExportSpecifier, shimast.KindImportEqualsDeclaration,
		shimast.KindModuleDeclaration:
		return true
	default:
		return false
	}
}

// isUsed records what code gets by a use of the name of a module or a namespace. A read of one member by
// its name gives nothing of it, a write gives this member, which a type can hide, and every other use
// gives the object itself. When the member is a module too, the same holds for its use, and a write puts
// another object in its place, which changes none of its own members.
func (names *moduleNames) isUsed(analyzer *Analyzer, name *shimast.Node) {
	module := analyzer.moduleBehind(name)
	if module == nil {
		return
	}

	access := namedAccess(name)

	switch {
	case access == nil, analyzer.callsWithModule(access):
		names.gives(analyzer, module)
	case isWriteTarget(access):
		names.writes(analyzer, module, access.Name().Text())
	default:
		names.isUsed(analyzer, access.Name())
	}
}

// writes records that code writes one member of a module, which is no module itself.
func (names *moduleNames) writes(analyzer *Analyzer, module *shimast.Symbol, name string) {
	for _, exported := range exportsOf(analyzer.checker, module) {
		target := analyzer.checker.SkipAlias(exported)
		if exported.Name() == name && target.Flags()&shimast.SymbolFlagsValueModule == noFlags {
			names.given[target] = true
		}
	}
}

// namedAccess is the access of a member by its name whose object is a name, or the access that ends with
// it, or nil.
func namedAccess(name *shimast.Node) *shimast.Node {
	object := name
	if name.Parent.Kind == shimast.KindPropertyAccessExpression && name.Parent.Name() == name {
		object = name.Parent
	}

	access := withOuter(object).Parent
	if access.Kind != shimast.KindPropertyAccessExpression || skipOuter(access.Expression()) != object {
		return nil
	}

	return access
}
