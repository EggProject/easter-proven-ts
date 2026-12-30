package analyze

import (
	"cmp"
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// A CommonJS file gives its exports by ordinary assignments, which can stand in any
// branch and run in any order. This file collects every value that a name of the
// exports can get anywhere in the file, and asks for a proof of each one, so neither
// the order nor the branch matters: before the first assignment there is no function to
// call. A use of exports, module or require in a form that is not listed here leaves
// the whole file undecided.

// The names that a CommonJS file gets from its runner, and the ones around them.
const (
	exportsName  = "exports"
	moduleName   = "module"
	requireName  = "require"
	markOfModule = "__esModule"
	// argumentsOfDefine is the number of arguments of Object.defineProperty.
	argumentsOfDefine = 3
)

// commonExports is what a CommonJS file can export.
type commonExports struct {
	common *commonFiles
	// members are the values that each name of the exports can get.
	members map[string][]*shimast.Node
	// unread is the place and the reason of a form that is not read, or empty.
	unread packageDoubt
	// wholes are the values that stand in the place of all exports: module.exports = value.
	wholes []*shimast.Node
	// stars are the modules whose names are all exported again.
	stars []*shimast.Node
}

// exportedCode is the code that an exported name can stand for: one function for each
// value that it can get.
type exportedCode struct {
	unread    packageDoubt
	functions []*shimast.Node
}

// moduleMember is a name of the exports of a file.
type moduleMember struct {
	file *shimast.SourceFile
	name string
}

// commonResolver finds the code behind a name of the exports of CommonJS files.
type commonResolver struct {
	analyzer *Analyzer
	// seen are the names on the way, because modules can import each other.
	seen map[moduleMember]bool
	// followed are the declarations that were read, because the value of a variable can
	// name itself.
	followed map[*shimast.Node]bool
	code     exportedCode
	// isFound says that a value is assigned, also one that nobody can call.
	isFound bool
}

// isCommonModule reports whether a file is CommonJS by its extension or its syntax.
func isCommonModule(file *shimast.SourceFile) bool {
	return !isEcmaScriptModule(file) && isJavaScript(string(file.FileName()))
}

// commonFunctions finds every function that a name of a CommonJS file can stand for.
// Node.js gives module.exports as the default import, and a bundler gives
// exports.default of a file with the mark __esModule, so both count.
func (analyzer *Analyzer) commonFunctions(file *shimast.SourceFile, name, member string) exportedCode {
	resolver := analyzer.newCommonResolver()

	switch {
	case name != defaultExport:
		resolver.member(file, name)
	case member == "":
		resolver.whole(file)
		resolver.member(file, defaultExport)
	default:
		resolver.member(file, member)

		ofBundler := analyzer.newCommonResolver()
		ofBundler.member(file, defaultExport)

		if ofBundler.isFound {
			resolver.doubt(file.AsNode(), "a bundler takes another object as the default import")
		}
	}

	if resolver.code.unread.reason == "" && len(resolver.code.functions) == settings.EmptyLength {
		resolver.doubt(file.AsNode(), "no function "+cmp.Or(member, name)+" is found in its exports")
	}

	return resolver.code
}

func (analyzer *Analyzer) newCommonResolver() *commonResolver {
	return &commonResolver{
		analyzer: analyzer, seen: map[moduleMember]bool{}, followed: map[*shimast.Node]bool{}, isFound: false,
		code: exportedCode{functions: nil, unread: packageDoubt{location: "", reason: ""}},
	}
}

// doubt notes the first place that is not read.
func (resolver *commonResolver) doubt(node *shimast.Node, reason string) {
	if resolver.code.unread.reason != "" {
		return
	}

	file := sourceFileOf(node)
	location := resolver.analyzer.relativeName(file)

	if node != file.AsNode() {
		location = resolver.analyzer.location(file, node)
	}

	resolver.code.unread = packageDoubt{location: location, reason: reason}
}

// exportsOf returns what a file exports, or nil after a doubt.
func (resolver *commonResolver) exportsOf(file *shimast.SourceFile) *commonExports {
	if !isCommonModule(file) {
		resolver.doubt(file.AsNode(), "a CommonJS file takes it with require, and it is no CommonJS file")

		return nil
	}

	exported := resolver.analyzer.commonExportsOf(file)
	if exported.unread.reason != "" {
		if resolver.code.unread.reason == "" {
			resolver.code.unread = exported.unread
		}

		return nil
	}

	return exported
}

// whole adds the functions that module.exports of a file can be.
func (resolver *commonResolver) whole(file *shimast.SourceFile) {
	if resolver.isSeen(moduleMember{file: file, name: ""}) {
		return
	}

	exported := resolver.exportsOf(file)
	if exported == nil {
		return
	}

	for _, value := range exported.wholes {
		resolver.value(value)
	}
}

func (resolver *commonResolver) isSeen(member moduleMember) bool {
	seen := resolver.seen[member]
	resolver.seen[member] = true

	return seen
}

// member adds the functions that a name of the exports of a file can be.
func (resolver *commonResolver) member(file *shimast.SourceFile, name string) {
	if resolver.isSeen(moduleMember{file: file, name: name}) {
		return
	}

	exported := resolver.exportsOf(file)
	if exported == nil {
		return
	}

	if change := resolver.analyzer.changeOfExports(file, name); change != nil {
		resolver.doubt(change, "this can give the export "+name+" another value")

		return
	}

	for _, value := range exported.members[name] {
		resolver.value(value)
	}

	for _, value := range exported.wholes {
		resolver.memberOfWhole(value, name)
	}

	if name == defaultExport {
		return
	}

	for _, star := range exported.stars {
		resolver.memberOfModule(star, name)
	}
}

// memberOfWhole adds what a name is in the object that stands in the place of all
// exports.
func (resolver *commonResolver) memberOfWhole(value *shimast.Node, name string) {
	value = assignedLast(value)
	if copied := resolver.analyzer.common.copiedExports(value); copied != nil {
		value = copied
	}

	switch {
	case resolver.analyzer.isFunctionValue(value):
		if change := resolver.analyzer.changeOfFunction(value); change != nil {
			resolver.doubt(change, "this can give the export "+name+" another value")
		}
	case value.Kind != shimast.KindObjectLiteralExpression:
		resolver.memberOfModule(value, name)
	default:
		resolver.memberOfObject(value, name)
	}
}

// memberOfObject adds what a name is in an object that is written there.
func (resolver *commonResolver) memberOfObject(value *shimast.Node, name string) {
	for _, property := range value.Properties() {
		switch {
		case nameOfMember(property) == "" || nameOfMember(property) == "__proto__":
			resolver.doubt(property, "the names of this object are not known")
		case nameOfMember(property) != name:
		case property.Kind == shimast.KindShorthandPropertyAssignment:
			resolver.symbol(property, resolver.analyzer.checker.GetShorthandAssignmentValueSymbol(property))
		case property.Kind == shimast.KindPropertyAssignment:
			resolver.value(gottenByHelper(property))
		default:
			resolver.doubt(property, "the export is a method or a getter")
		}
	}
}

// memberOfModule adds what a name is in the exports of the module that an expression
// gives.
func (resolver *commonResolver) memberOfModule(expression *shimast.Node, name string) {
	file := resolver.analyzer.requiredFile(expression)
	if file == nil {
		resolver.doubt(expression, "it is not known which file "+
			nodeText(sourceFileOf(expression), expression)+" stands for")

		return
	}

	resolver.member(file, name)
}

// assignedLast is the value that a chain such as exports = module.exports = value gives.
func assignedLast(value *shimast.Node) *shimast.Node {
	for {
		value = skipOuter(value)
		if value.Kind != shimast.KindBinaryExpression ||
			value.AsBinaryExpression().OperatorToken.Kind != shimast.KindEqualsToken {
			return value
		}

		value = value.AsBinaryExpression().Right
	}
}

// value adds the function that an expression stands for. A value that nobody can call
// adds nothing.
func (resolver *commonResolver) value(value *shimast.Node) {
	value = assignedLast(value)
	resolver.isFound = true

	switch value.Kind {
	case shimast.KindVoidExpression, shimast.KindNullKeyword, shimast.KindNumericLiteral, shimast.KindStringLiteral,
		shimast.KindTrueKeyword, shimast.KindFalseKeyword, shimast.KindObjectLiteralExpression:
	case shimast.KindFunctionExpression, shimast.KindArrowFunction:
		resolver.function(value)
	case shimast.KindIdentifier:
		resolver.symbol(value, resolver.analyzer.checker.GetSymbolAtLocation(value))
	case shimast.KindPropertyAccessExpression:
		resolver.memberOfModule(value.Expression(), value.Name().Text())
	case shimast.KindCallExpression:
		resolver.called(value)
	default:
		resolver.doubt(value, "the export is no function that is written there")
	}
}

// called adds the function that a call of require gives.
func (resolver *commonResolver) called(call *shimast.Node) {
	if resolver.analyzer.common.copiedExports(call) != nil {
		return
	}

	if file := resolver.analyzer.requiredFile(call); file != nil {
		resolver.whole(file)

		return
	}

	resolver.doubt(call, "the export is what a call gives")
}

// isFunctionValue reports whether an expression is a function that is written there, or
// its name.
func (analyzer *Analyzer) isFunctionValue(value *shimast.Node) bool {
	if value.Kind == shimast.KindIdentifier {
		declaration := onlyDeclarationIn(sourceFileOf(value), analyzer.checker.GetSymbolAtLocation(value))

		switch {
		case declaration == nil || analyzer.common.isAssignedAgain(declaration):
			return false
		case declaration.Kind == shimast.KindVariableDeclaration && declaration.Initializer() != nil:
			value = skipOuter(declaration.Initializer())
		default:
			value = declaration
		}
	}

	return isCodeOfFunction(value)
}

// function adds the code of a function that a declaration or an expression writes.
func (resolver *commonResolver) function(declaration *shimast.Node) {
	function, unread := resolver.analyzer.functionOf(declaration)
	if unread.reason == "" && !isStrictCode(function) {
		unread.reason = whySloppyCodeIsNotRead(function)
	}

	if unread.reason != "" {
		if resolver.code.unread.reason == "" {
			resolver.code.unread = unread
		}

		return
	}

	if !slices.Contains(resolver.code.functions, function) {
		resolver.code.functions = append(resolver.code.functions, function)
	}
}

// symbol adds the function that a name stands for.
func (resolver *commonResolver) symbol(use *shimast.Node, symbol *shimast.Symbol) {
	resolver.isFound = true

	declaration := onlyDeclarationIn(sourceFileOf(use), symbol)

	switch {
	case declaration == nil:
		resolver.doubt(use, "the name has no single declaration in the file")
	case resolver.followed[declaration]:
	default:
		resolver.followed[declaration] = true
		resolver.declaration(declaration)
	}
}

// declaration adds the function that a declaration of a file gives its name.
func (resolver *commonResolver) declaration(declaration *shimast.Node) {
	switch {
	case declaration.Kind == shimast.KindFunctionDeclaration:
		resolver.function(declaration)
	case resolver.analyzer.common.isAssignedAgain(declaration):
		resolver.doubt(declaration, "the file assigns "+declaration.Name().Text()+" again")
	case declaration.Kind == shimast.KindVariableDeclaration && declaration.Initializer() != nil:
		resolver.value(declaration.Initializer())
	case isTakenByName(declaration):
		resolver.memberOfModule(declaration.Parent.Parent.Initializer(), takenName(declaration))
	default:
		resolver.doubt(declaration, "the value of the name is not known")
	}
}

// onlyDeclarationIn is the only declaration of a symbol, when it stands in the file.
func onlyDeclarationIn(file *shimast.SourceFile, symbol *shimast.Symbol) *shimast.Node {
	if symbol == nil || len(symbol.Declarations()) != singleDeclaration {
		return nil
	}

	if declaration := symbol.Declarations()[settings.FirstElement]; sourceFileOf(declaration) == file {
		return declaration
	}

	return nil
}

// isAssignedAgain reports whether a declaration is no name that keeps its value.
func (common *commonFiles) isAssignedAgain(declaration *shimast.Node) bool {
	name := declaration.Name()

	return name == nil || name.Kind != shimast.KindIdentifier ||
		common.assignedIn(sourceFileOf(declaration))[name.Text()]
}

// isTakenByName reports whether a declaration is a name in a pattern such as
// const { compare } = require("./compare").
func isTakenByName(declaration *shimast.Node) bool {
	if declaration.Kind != shimast.KindBindingElement || declaration.Initializer() != nil ||
		declaration.AsBindingElement().DotDotDotToken != nil || takenName(declaration) == "" {
		return false
	}

	pattern := declaration.Parent

	return pattern.Kind == shimast.KindObjectBindingPattern && pattern.Parent.Kind == shimast.KindVariableDeclaration &&
		pattern.Parent.Initializer() != nil
}

// takenName is the name of the member that a name in a pattern takes, or "".
func takenName(element *shimast.Node) string {
	if name := element.PropertyName(); name != nil {
		if name.Kind == shimast.KindIdentifier || name.Kind == shimast.KindStringLiteral {
			return name.Text()
		}

		return ""
	}

	return textOfName(element.Name())
}

// requiredFile is the file that an expression takes with require, itself or through the
// name of a variable that nothing assigns again, or nil.
func (analyzer *Analyzer) requiredFile(expression *shimast.Node) *shimast.SourceFile {
	expression = skipOuter(expression)

	if expression.Kind == shimast.KindIdentifier {
		declaration := onlyDeclarationIn(sourceFileOf(expression), analyzer.checker.GetSymbolAtLocation(expression))
		if declaration == nil || declaration.Kind != shimast.KindVariableDeclaration ||
			declaration.Initializer() == nil || analyzer.common.isAssignedAgain(declaration) {
			return nil
		}

		expression = skipOuter(declaration.Initializer())
	}

	known, isKnown := analyzer.common.required[expression]
	if !isKnown {
		known = analyzer.loadedByRequire(expression)
		analyzer.common.required[expression] = known
	}

	return known
}

// loadedByRequire is the file of the same package that a call of require loads, or nil.
func (analyzer *Analyzer) loadedByRequire(call *shimast.Node) *shimast.SourceFile {
	specifier := requiredName(call)
	if !strings.HasPrefix(specifier, ".") || !analyzer.isOfRunner(call.Expression()) {
		return nil
	}

	return analyzer.fileAt(sourceFileOf(call), specifier)
}

// requiredName is the name in a call such as require("./price"), or "".
func requiredName(call *shimast.Node) string {
	if call.Kind != shimast.KindCallExpression || len(call.Arguments()) != singleArgument ||
		!hasName(call.Expression(), requireName) ||
		call.Arguments()[settings.FirstElement].Kind != shimast.KindStringLiteral {
		return ""
	}

	return call.Arguments()[settings.FirstElement].Text()
}

func hasName(node *shimast.Node, name string) bool {
	return node != nil && node.Kind == shimast.KindIdentifier && node.Text() == name
}

// isStrictCode reports whether a function runs as strict code, by the directive of its
// file or of a function around it.
func isStrictCode(function *shimast.Node) bool {
	if startsStrict(sourceFileOf(function).Statements.Nodes) {
		return true
	}

	for current := function; current != nil; current = enclosingFunction(current) {
		if body := current.Body(); body != nil && body.Kind == shimast.KindBlock &&
			startsStrict(body.AsBlock().Statements.Nodes) {
			return true
		}
	}

	return false
}

// startsStrict reports whether statements begin with the directive "use strict".
func startsStrict(statements []*shimast.Node) bool {
	for _, statement := range statements {
		if !isDirective(statement) {
			return false
		}

		// An escape sequence in the text makes it another directive.
		written := nodeText(sourceFileOf(statement), statement.AsExpressionStatement().Expression)
		if written == `"use strict"` || written == "'use strict'" {
			return true
		}
	}

	return false
}

// whySloppyCodeIsNotRead is the reason for which a function without "use strict" can do
// something else than the same code with it, or "". The other differences are in forms
// that no proof reads: this, arguments, eval, with, and writes that fail.
func whySloppyCodeIsNotRead(function *shimast.Node) string {
	const inSloppyCode = ", and the code runs without \"use strict\""

	names := map[string]bool{}

	for _, parameter := range function.Parameters() {
		if name := parameter.Name(); name.Kind == shimast.KindIdentifier {
			if names[name.Text()] {
				return "two parameters have the name " + name.Text() + inSloppyCode
			}

			names[name.Text()] = true
		}
	}

	if declaresInBlock(function.Body()) {
		return "a block declares a function" + inSloppyCode
	}

	return ""
}

// declaresInBlock reports whether code declares a function in a block, which also gives
// a variable of the function around it a value without "use strict".
func declaresInBlock(node *shimast.Node) bool {
	if node.Kind == shimast.KindFunctionDeclaration && !shimast.IsFunctionLike(node.Parent.Parent) {
		return true
	}

	return node.ForEachChild(declaresInBlock)
}
