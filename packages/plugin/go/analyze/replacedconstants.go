package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimcore "github.com/microsoft/typescript-go/shim/core"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// A module of CommonJS keeps what it exports as members of an ordinary object, and every read of an
// exported name, also in the module itself, reads the member
// (https://nodejs.org/api/modules.html#moduleexports). A namespace is such an object too
// (https://www.typescriptlang.org/docs/handbook/namespaces-and-modules.html). So code that has the object gives a
// constant another value. The object of an ECMAScript module refuses every write
// (https://tc39.es/ecma262/#sec-module-namespace-exotic-objects-set-p-v-receiver).

// holdsWritten reports whether a variable, which can be nil, is a constant that has the value of its
// declaration at every read.
func (analyzer *Analyzer) holdsWritten(symbol *shimast.Symbol) bool {
	return symbol != nil && isNamedConstant(symbol.ValueDeclaration()) && !analyzer.isReplaceable(symbol)
}

// isReplaceable reports whether code can write a variable through the object of its module or namespace.
func (analyzer *Analyzer) isReplaceable(symbol *shimast.Symbol) bool {
	if !analyzer.moduleNames().given[symbol] || symbol.ValueDeclaration() == nil {
		return false
	}

	for around := symbol.ValueDeclaration(); around != nil; around = around.Parent {
		if around.Kind == shimast.KindModuleDeclaration {
			return true
		}
	}

	return !analyzer.isECMAScriptModule(sourceFileOf(symbol.ValueDeclaration()))
}

// isECMAScriptModule reports whether a file is an ECMAScript module when it runs.
func (analyzer *Analyzer) isECMAScriptModule(file *shimast.SourceFile) bool {
	format := analyzer.program.TSProgram.GetEmitModuleFormatOfFile(file)

	return format >= shimcore.ModuleKindES2015 && format <= shimcore.ModuleKindESNext ||
		format == shimcore.ModuleKindPreserve
}

// isGivenByPlatform reports whether a name, such as exports, module or process, is the variable that Node.js
// gives to a file: a declaration without a value only describes it.
func (analyzer *Analyzer) isGivenByPlatform(name *shimast.Node) bool {
	if isNameOfMember(name) ||
		!shimast.IsExpressionNode(name) && name.Parent.Kind != shimast.KindShorthandPropertyAssignment {
		return false
	}

	symbol := analyzer.symbolOfUse(name)

	return symbol == nil || !slices.ContainsFunc(symbol.Declarations(), func(declaration *shimast.Node) bool {
		return analyzer.isProjectFile(sourceFileOf(declaration)) && !isAmbient(declaration)
	})
}

// namesOwnObject reports whether a node of a file of CommonJS is this, exports or module.exports, which
// are the object of the module.
func (analyzer *Analyzer) namesOwnObject(node *shimast.Node) bool {
	switch {
	case node.Kind == shimast.KindThisKeyword:
		return ownerOfThis(node) == nil
	case node.Kind != shimast.KindIdentifier:
		return false
	case node.Text() == moduleName:
		return hasName(node.Parent.Name(), exportsName) && analyzer.isGivenByPlatform(node)
	default:
		return node.Text() == exportsName && analyzer.isGivenByPlatform(node)
	}
}

// reachesLoadedModules reports whether a file can reach the object of a module that it does not name,
// for example through the list of the loaded ones. Every use that is not known to lead to none counts.
func (analyzer *Analyzer) reachesLoadedModules(file *shimast.SourceFile) bool {
	isHarmless := func(use *shimast.Node) bool {
		return use.Kind != shimast.KindIdentifier || !analyzer.isGivenByPlatform(use) || namesHarmlessMember(use)
	}

	return slices.ContainsFunc([]string{processName, "globalThis", globalScope}, func(name string) bool {
		return analyzer.firstUse(file, name, isHarmless) != nil
	}) || !analyzer.isECMAScriptModule(file) && analyzer.leavesByRunner(file) ||
		firstNode(file.AsNode(), leadsToLoader) != nil
}

// leadsToLoader reports whether a node names a way of Node.js to the modules that were loaded. The use of
// require is no part of it: leavesByRunner looks at it.
func leadsToLoader(node *shimast.Node) bool {
	return loadsByOtherWay(node) && !hasName(node, requireName) ||
		node.Kind == shimast.KindStringLiteral && namesLoader(node.Text()) && isSpecifier(node)
}

// leavesByRunner reports whether a file of CommonJS uses what Node.js gives to it to reach another file.
func (analyzer *Analyzer) leavesByRunner(file *shimast.SourceFile) bool {
	named := analyzer.usesIn(file).written

	return slices.ContainsFunc(named[argumentsName], isOfFile) ||
		slices.ContainsFunc(slices.Concat(named[moduleName], named[requireName]), func(use *shimast.Node) bool {
			return analyzer.isGivenByPlatform(use) && !analyzer.reachesNoFile(use)
		})
}

// isSpecifier reports whether a text names the module of an import.
func isSpecifier(text *shimast.Node) bool {
	switch text.Parent.Kind {
	case shimast.KindImportDeclaration, shimast.KindExportDeclaration, shimast.KindExternalModuleReference,
		shimast.KindCallExpression:
		return true
	default:
		return false
	}
}

// callsWithModule reports whether an access of a member is the function of a call that can use its object as
// this.
func (analyzer *Analyzer) callsWithModule(access *shimast.Node) bool {
	outer := withOuter(access)

	switch parent := outer.Parent; parent.Kind {
	case shimast.KindCallExpression:
		return parent.Expression() == outer && !analyzer.isWithoutThis(access.Name())
	case shimast.KindTaggedTemplateExpression:
		return !analyzer.isWithoutThis(access.Name())
	default:
		return false
	}
}

// isWithoutThis reports whether a name stands for functions of the project that do not use this.
// TypeScript asks for a parameter this where a function uses it.
func (analyzer *Analyzer) isWithoutThis(name *shimast.Node) bool {
	symbol := analyzer.valueSymbol(name)
	if symbol == nil || len(symbol.Declarations()) == settings.EmptyLength {
		return false
	}

	return !slices.ContainsFunc(symbol.Declarations(), func(declaration *shimast.Node) bool {
		function := declaration
		if isNamedConstant(declaration) {
			function = skipOuter(declaration.Initializer())
		}

		return function.Kind != shimast.KindArrowFunction &&
			(function.Kind != shimast.KindFunctionDeclaration || leadingThisParameters(function) > settings.EmptyLength)
	})
}
