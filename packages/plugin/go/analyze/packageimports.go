package analyze

import (
	"cmp"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// A call says which function of a package runs through the name that it calls. This file
// follows that name to the import or export that takes it from the package, as ResolveExport
// of ECMAScript does: through the files of the project that export it again, constants, and
// the objects with all names of a module.

// packageImport is a name that a file imports with a specifier. exported is
// "" for the object with all names, and member is a name in the default export.
type packageImport struct {
	importing *shimast.SourceFile
	specifier string
	exported  string
	member    string
}

// importedValue is what an expression stands for: a name of a package, or the object with
// all names of a module of the project.
type importedValue struct {
	module    *shimast.Symbol
	ofPackage packageImport
}

// importFollower follows names to the packages that they come from.
type importFollower struct {
	analyzer *Analyzer
	// followed are the names that are being followed, because a file can export its own
	// names again.
	followed map[exportedName]bool
	// again is that of packageCode.
	again map[*shimast.Symbol]exportsAgain
}

// exportsAgain are the statements export * from "prices" of a module by the names that each
// of them gives.
type exportsAgain map[string][]*shimast.Node

// exportedName is a name that a module exports, or a symbol without one.
type exportedName struct {
	symbol *shimast.Symbol
	name   string
}

// importOf is the name of a package that an expression stands for.
func (analyzer *Analyzer) importOf(code *packageCode, node *shimast.Node) (packageImport, bool) {
	follower := &importFollower{analyzer: analyzer, followed: map[exportedName]bool{}, again: code.again}
	found := follower.expression(node)

	// Only a package that is a function itself, by export = in its types, can be called
	// as the object with all names.
	if found != nil && found.module == nil && found.ofPackage.exported == "" {
		found.ofPackage.exported = defaultExport
	}

	if found == nil || found.module != nil {
		return packageImport{importing: nil, specifier: "", exported: "", member: ""}, false
	}

	return found.ofPackage, true
}

// expression follows an expression, and gives nil for one that is not followed.
func (follower *importFollower) expression(node *shimast.Node) *importedValue {
	node = skipOuter(node)

	if node.Kind == shimast.KindIdentifier {
		return follower.symbol(follower.analyzer.checker.GetSymbolAtLocation(node))
	}

	if name := accessedName(node); name != nil {
		return follower.member(follower.expression(node.Expression()), name.Text())
	}

	if node.Kind == shimast.KindAwaitExpression {
		return follower.awaited(skipOuter(node.Expression()))
	}

	return nil
}

// awaited follows await import("prices").
func (follower *importFollower) awaited(call *shimast.Node) *importedValue {
	if call.Kind != shimast.KindCallExpression || call.Expression().Kind != shimast.KindImportKeyword ||
		len(call.Arguments()) == settings.EmptyLength {
		return nil
	}

	specifier := skipOuter(call.Arguments()[settings.FirstElement])
	if !isTextLiteral(specifier) {
		return nil
	}

	return follower.imported(specifier, "")
}

// member follows a name in an object.
func (follower *importFollower) member(object *importedValue, name string) *importedValue {
	switch {
	case object == nil || object.ofPackage.member != "":
		return nil
	case object.module != nil:
		return follower.export(object.module, name)
	case object.ofPackage.exported == "":
		object.ofPackage.exported = name
	case object.ofPackage.exported == defaultExport:
		object.ofPackage.member = name
	default:
		return nil
	}

	return object
}

// symbol follows a name that an import, an export or a constant declares.
func (follower *importFollower) symbol(symbol *shimast.Symbol) *importedValue {
	if symbol == nil || len(symbol.Declarations()) != singleDeclaration || !follower.enter(symbol, "") {
		return nil
	}

	declaration := symbol.Declarations()[settings.FirstElement]

	switch declaration.Kind {
	case shimast.KindImportClause, shimast.KindNamespaceImport, shimast.KindImportSpecifier,
		shimast.KindNamespaceExport:
		return follower.imported(statementOfModule(declaration).ModuleSpecifier(), sourceName(declaration))
	case shimast.KindImportEqualsDeclaration:
		return follower.required(declaration.AsImportEqualsDeclaration().ModuleReference)
	case shimast.KindExportSpecifier:
		return follower.exportSpecifier(symbol, declaration)
	case shimast.KindExportAssignment:
		return follower.expression(declaration.Expression())
	case shimast.KindVariableDeclaration, shimast.KindBindingElement:
		return follower.constant(declaration)
	default:
		return nil
	}
}

// enter reports whether a name is not being followed yet, and notes it.
func (follower *importFollower) enter(symbol *shimast.Symbol, name string) bool {
	followed := exportedName{symbol: symbol, name: name}
	isNew := !follower.followed[followed]
	follower.followed[followed] = true

	return isNew
}

// sourceName is the name in the module, as priceOf in { priceOf as price }, or "" for all
// names.
func sourceName(declaration *shimast.Node) string {
	switch declaration.Kind {
	case shimast.KindImportClause:
		return defaultExport
	case shimast.KindNamespaceImport, shimast.KindNamespaceExport:
		return ""
	default:
		return cmp.Or(declaration.PropertyName(), declaration.Name()).Text()
	}
}

// statementOfModule is the import or the export around a name in it.
func statementOfModule(declaration *shimast.Node) *shimast.Node {
	for declaration.Kind != shimast.KindImportDeclaration && declaration.Kind != shimast.KindExportDeclaration {
		declaration = declaration.Parent
	}

	return declaration
}

// exportSpecifier follows export { priceOf } and export { priceOf } from "prices".
func (follower *importFollower) exportSpecifier(symbol *shimast.Symbol, specifier *shimast.Node) *importedValue {
	if statement := specifier.Parent.Parent; statement.ModuleSpecifier() != nil {
		return follower.imported(statement.ModuleSpecifier(), sourceName(specifier))
	}

	return follower.symbol(follower.analyzer.checker.GetImmediateAliasedSymbol(symbol))
}

// required follows import prices = require("prices") and import own = prices.priceOf.
func (follower *importFollower) required(reference *shimast.Node) *importedValue {
	switch reference.Kind {
	case shimast.KindExternalModuleReference:
		return follower.imported(reference.Expression(), "")
	case shimast.KindQualifiedName:
		name := reference.AsQualifiedName()

		return follower.member(follower.required(name.Left), name.Right.Text())
	default:
		return follower.expression(reference)
	}
}

// constant follows const price = priceOf and const { priceOf } = prices.
func (follower *importFollower) constant(declaration *shimast.Node) *importedValue {
	if declaration.Kind == shimast.KindVariableDeclaration {
		if !isConstantDeclaration(declaration) || declaration.Initializer() == nil {
			return nil
		}

		return follower.expression(declaration.Initializer())
	}

	name, pattern := declaration.PropertyName(), declaration.Parent
	if name == nil {
		name = declaration.Name()
	}

	if pattern.Kind != shimast.KindObjectBindingPattern || name.Kind == shimast.KindComputedPropertyName ||
		declaration.Initializer() != nil || declaration.AsBindingElement().DotDotDotToken != nil ||
		pattern.Parent.Kind != shimast.KindVariableDeclaration {
		return nil
	}

	return follower.member(follower.constant(pattern.Parent), name.Text())
}

// imported follows a name of the module that a specifier names. The name "" stands for
// the object with all of them.
func (follower *importFollower) imported(specifier *shimast.Node, name string) *importedValue {
	module := follower.projectModule(specifier)

	switch {
	case module == nil:
		return &importedValue{module: nil, ofPackage: packageImport{
			importing: sourceFileOf(specifier),
			specifier: specifier.Text(), exported: name, member: "",
		}}
	case name == "" && module.Exports().Get(exportEquals) != nil:
		return follower.symbol(module.Exports().Get(exportEquals))
	case name == "":
		return &importedValue{
			module: module, ofPackage: packageImport{importing: nil, specifier: "", exported: "", member: ""},
		}
	default:
		return follower.export(module, name)
	}
}

// projectModule is the module of the project that a specifier names, or nil.
func (follower *importFollower) projectModule(specifier *shimast.Node) *shimast.Symbol {
	module := follower.analyzer.checker.GetSymbolAtLocation(specifier)
	if module == nil || module.ValueDeclaration() == nil ||
		module.ValueDeclaration().Kind != shimast.KindSourceFile ||
		!follower.analyzer.isProjectFile(module.ValueDeclaration().AsSourceFile()) {
		return nil
	}

	return module
}

// export follows a name that a module of the project exports. A name of its own comes
// before one of export * from "prices", which never gives the default export.
func (follower *importFollower) export(module *shimast.Symbol, name string) *importedValue {
	if !follower.enter(module, name) {
		return nil
	}

	if whole := module.Exports().Get(exportEquals); whole != nil {
		return follower.ofWhole(whole, name)
	}

	if own := module.Exports().Get(name); own != nil {
		return follower.symbol(own)
	}

	for _, statement := range follower.exportedAgain(module)[name] {
		if found := follower.imported(statement.ModuleSpecifier(), name); found != nil {
			return found
		}
	}

	return nil
}

// ofWhole follows a name of a module with export =, whose value is also its default export.
func (follower *importFollower) ofWhole(whole *shimast.Symbol, name string) *importedValue {
	object := follower.symbol(whole)
	if name == defaultExport {
		return object
	}

	return follower.member(object, name)
}

// exportedAgain are the names that a module takes from others with export *. They are read
// once for each module, because a project calls many names of one such file.
func (follower *importFollower) exportedAgain(module *shimast.Symbol) exportsAgain {
	known, isKnown := follower.again[module]
	if isKnown {
		return known
	}

	known = exportsAgain{}

	for _, statement := range module.ValueDeclaration().AsSourceFile().Statements.Nodes {
		if statement.Kind == shimast.KindExportDeclaration && statement.AsExportDeclaration().ExportClause == nil {
			known.add(follower.analyzer, statement)
		}
	}

	delete(known, defaultExport)

	follower.again[module] = known

	return known
}

// add adds the names that a statement export * from "prices" gives.
func (again exportsAgain) add(analyzer *Analyzer, statement *shimast.Node) {
	source := analyzer.checker.GetSymbolAtLocation(statement.ModuleSpecifier())
	if source == nil {
		return
	}

	for _, exported := range analyzer.checker.GetExportsOfModule(source) {
		again[exported.Name()] = append(again[exported.Name()], statement)
	}
}
