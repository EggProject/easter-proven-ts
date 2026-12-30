package analyze

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// commonFiles is what was read of the CommonJS files of a program.
type commonFiles struct {
	analyzer *Analyzer
	exports  map[*shimast.SourceFile]*commonExports
	// unread are the answers of whyFileIsNotRead.
	unread map[*shimast.SourceFile]string
	// required are the files that the calls of require give, or nil.
	required map[*shimast.Node]*shimast.SourceFile
	// assigned are the names that each file assigns after their declaration.
	assigned map[*shimast.SourceFile]map[string]bool
	// helpers are the declarations of helpers that countHelpers counted in each file.
	helpers map[*shimast.SourceFile]map[string]int
	// changes are the places that can change the exports, or nil until they are read.
	changes *changesOfExports
	// builtIns is what namesOfBuiltIns found, or nil until it is asked.
	builtIns map[string]bool
	// uses are the uses of the texts that a question about a variable asked for.
	uses map[nameInFile]*usesOfText
	// numbers are the answers of isCounter.
	numbers *variableAnswers
	// keeping are the answers of staysInVariable, by whether the value may leave.
	keeping map[bool]*variableAnswers
	// foreign are the files that give a function the prototype of another file.
	foreign map[*shimast.SourceFile]bool
	// origins are the answers of originOf, without those that are the node itself.
	origins map[*shimast.Node]*shimast.Node
	// texts are the texts that textOf read.
	texts *writtenTexts
	// harmless are the names of harmlessGlobals and globalObjects.
	harmless map[string]bool
	// copies are the answers of copiedExports for the calls of __toCommonJS.
	copies map[*shimast.Node]*shimast.Node
}

func newCommonFiles(analyzer *Analyzer) *commonFiles {
	harmless := map[string]bool{}
	addAll(harmless, slices.Concat(harmlessGlobals(), globalObjects()))

	return &commonFiles{
		analyzer: analyzer, unread: map[*shimast.SourceFile]string{},
		exports: map[*shimast.SourceFile]*commonExports{}, required: map[*shimast.Node]*shimast.SourceFile{},
		assigned: map[*shimast.SourceFile]map[string]bool{}, helpers: map[*shimast.SourceFile]map[string]int{},
		changes: nil, builtIns: nil, uses: map[nameInFile]*usesOfText{}, numbers: newVariableAnswers(),
		keeping: map[bool]*variableAnswers{true: newVariableAnswers(), false: newVariableAnswers()},
		foreign: map[*shimast.SourceFile]bool{}, origins: map[*shimast.Node]*shimast.Node{},
		texts:    &writtenTexts{analyzer: analyzer, known: map[*shimast.Node]*string{}},
		harmless: harmless, copies: map[*shimast.Node]*shimast.Node{},
	}
}

// assignedIn are the names that a file assigns after their declaration.
func (common *commonFiles) assignedIn(file *shimast.SourceFile) map[string]bool {
	known, isKnown := common.assigned[file]
	if !isKnown {
		known = namesAssignedAnywhere(file.Statements.Nodes)
		for name, identifiers := range common.analyzer.usesIn(file).written {
			known[name] = known[name] || declareTwice(identifiers)
		}

		common.assigned[file] = known
	}

	return known
}

// declareTwice reports whether some uses of one name declare a function and, in the same
// function around it, a second function or a variable of var. JavaScript makes one variable
// of the two, and TypeScript two symbols.
func declareTwice(identifiers []*shimast.Node) bool {
	kinds := map[*shimast.Node][]shimast.Kind{}

	for _, name := range identifiers {
		if declaration := name.Parent; declaration.Name() == name && isHoisted(declaration) {
			around := enclosingFunction(declaration)
			kinds[around] = append(kinds[around], declaration.Kind)
		}
	}

	return slices.ContainsFunc(slices.Collect(maps.Values(kinds)), func(declared []shimast.Kind) bool {
		return len(declared) > singleDeclaration && slices.Contains(declared, shimast.KindFunctionDeclaration)
	})
}

// isHoisted reports whether a declaration gives a variable of the whole function around it,
// also a function in a block, which does so without "use strict".
func isHoisted(declaration *shimast.Node) bool {
	return declaration.Kind == shimast.KindFunctionDeclaration ||
		declaration.Kind == shimast.KindVariableDeclaration && declaration.Parent != nil &&
			declaration.Parent.Flags&shimast.NodeFlagsBlockScoped == noFlags
}

// The forms in which a CommonJS file uses exports, module and require. The texts of
// the helpers are those that TypeScript and Babel write: only the same text does what
// the name of the helper says.

const (
	// starOfTypeScript is what TypeScript writes for export * from.
	starOfTypeScript = `(this&&this.__exportStar)||function(m,exports){for(varpinm)if(p!=="default"&&` +
		`!Object.prototype.hasOwnProperty.call(exports,p))__createBinding(exports,m,p);}`
	// starOfBabel is what Babel writes for export * from a module with a name.
	starOfBabel = `Object.keys(%[1]s).forEach(function(key){if(key==="default"||key==="__esModule")return;` +
		`%[2]sif(keyinexports&&exports[key]===%[1]s[key])return;` +
		`Object.defineProperty(exports,key,{enumerable:true,get:function(){return%[1]s[key];}});});`
	// ownNamesOfBabel stands in starOfBabel when the file has exports of its own.
	ownNamesOfBabel = `if(Object.prototype.hasOwnProperty.call(_exportNames,key))return;`
	exportStarName  = "__exportStar"
	// valueName is the name of the value in a property descriptor, and in the result of a
	// step of an iterator.
	valueName = "value"
	// argumentsOfStar is the number of arguments of __exportStar.
	argumentsOfStar = 2
)

// knownHelpers are the texts that TypeScript and esbuild wrote so far for the helpers
// that export names, without white space.
func knownHelpers() map[string][]string {
	const (
		bindingStart = `(this&&this.__createBinding)||(Object.create?(function(o,m,k,k2){if(k2===undefined)k2=k;`
		bindingEnd   = `}):(function(o,m,k,k2){if(k2===undefined)k2=k;o[k2]=m[k];}))`
	)

	return map[string][]string{
		exportStarName: {starOfTypeScript},
		"__createBinding": {
			bindingStart + `Object.defineProperty(o,k2,{enumerable:true,get:function(){returnm[k];}});` +
				bindingEnd,
			bindingStart + `vardesc=Object.getOwnPropertyDescriptor(m,k);` +
				`if(!desc||("get"indesc?!m.__esModule:desc.writable||desc.configurable)){` +
				`desc={enumerable:true,get:function(){returnm[k];}};}Object.defineProperty(o,k2,desc);` + bindingEnd,
		},
		"__defProp":         {`Object.defineProperty`},
		"__getOwnPropDesc":  {`Object.getOwnPropertyDescriptor`},
		"__getOwnPropNames": {`Object.getOwnPropertyNames`},
		"__hasOwnProp":      {`Object.prototype.hasOwnProperty`},
		exportOfESBuild: {
			`(target,all)=>{for(varnameinall)__defProp(target,name,{get:all[name],enumerable:true});}`,
		},
		"__copyProps": {
			`(to,from,except,desc)=>{if(from&&typeoffrom==="object"||typeoffrom==="function"){` +
				`for(letkeyof__getOwnPropNames(from))if(!__hasOwnProp.call(to,key)&&key!==except)` +
				`__defProp(to,key,{get:()=>from[key],` +
				`enumerable:!(desc=__getOwnPropDesc(from,key))||desc.enumerable});` +
				`}returnto;}`,
		},
		starOfESBuild: {
			`(target,mod,secondTarget)=>(__copyProps(target,mod,"default"),` +
				`secondTarget&&__copyProps(secondTarget,mod,"default"))`,
		},
		copyOfESBuild: {`(mod)=>__copyProps(__defProp({},"__esModule",{value:true}),mod)`},
	}
}

// hasHelpers reports whether the statements of a file declare helpers once, with a text
// that the tool writes, and nothing assigns them again.
func (common *commonFiles) hasHelpers(file *shimast.SourceFile, names ...string) bool {
	declared, isKnown := common.helpers[file]
	if !isKnown {
		declared = map[string]int{}
		for _, statement := range file.Statements.Nodes {
			countHelpers(declared, statement)
		}

		common.helpers[file] = declared
	}

	assigned := common.assignedIn(file)

	return !slices.ContainsFunc(names, func(name string) bool {
		return declared[name] != singleDeclaration || assigned[name] ||
			slices.ContainsFunc(common.analyzer.usesIn(file).written[name], isAnotherOfHelper)
	})
}

// isAnotherOfHelper reports whether a name with the text of a helper is another variable
// than that of the file, or a member that this.__exportStar in the helper would take.
func isAnotherOfHelper(name *shimast.Node) bool {
	parent := name.Parent
	if parent.Kind == shimast.KindPropertyAccessExpression && parent.Name() == name {
		return parent.Expression().Kind != shimast.KindThisKeyword
	}

	return parent.Kind != shimast.KindVariableDeclaration && parent.Name() == name ||
		parent.Kind == shimast.KindVariableDeclaration && enclosingFunction(parent) != nil
}

// countHelpers counts what a statement declares. A function of the same name replaces a
// helper.
func countHelpers(declared map[string]int, statement *shimast.Node) {
	if statement.Kind == shimast.KindFunctionDeclaration && statement.Name() != nil {
		declared[statement.Name().Text()] += unlikeHelper
	}

	if statement.Kind == shimast.KindVariableStatement {
		list := statement.AsVariableStatement().DeclarationList.AsVariableDeclarationList()
		for _, one := range list.Declarations.Nodes {
			countHelper(declared, one)
		}
	}
}

// countHelper counts a variable, as one when it is a helper with the text of its tool.
func countHelper(declared map[string]int, variable *shimast.Node) {
	if variable.Name().Kind != shimast.KindIdentifier {
		return
	}

	name := variable.Name().Text()
	if hasTextOfHelper(variable) {
		declared[name]++
	} else {
		declared[name] += unlikeHelper
	}
}

// hasTextOfHelper reports whether a variable with a name has the name and the text of a
// helper. The names of all helpers start alike, so that the text of nothing else is read.
func hasTextOfHelper(variable *shimast.Node) bool {
	name := variable.Name().Text()

	return variable.Initializer() != nil && strings.HasPrefix(name, "__") &&
		slices.Contains(knownHelpers()[name], withoutSpaces(variable.Initializer()))
}

// unlikeHelper is what a declaration with another text counts, so that no name with one
// is a helper.
const unlikeHelper = 2

// The helpers of esbuild, and those that each one calls.
const (
	exportOfESBuild = "__export"
	starOfESBuild   = "__reExport"
	copyOfESBuild   = "__toCommonJS"
)

func (common *commonFiles) hasHelpersOfESBuild(file *shimast.SourceFile, name string) bool {
	return common.hasHelpers(file, name, "__defProp", "__getOwnPropDesc", "__getOwnPropNames", "__hasOwnProp",
		"__copyProps", exportOfESBuild)
}

// copiedExports is the object with the names of the exports in what esbuild writes for
// an ES module: __export(names, { priceOf: () => priceOf }) and
// module.exports = __toCommonJS(names); nil for any other value.
func (common *commonFiles) copiedExports(value *shimast.Node) *shimast.Node {
	if value.Kind != shimast.KindCallExpression || !hasName(value.Expression(), copyOfESBuild) ||
		len(value.Arguments()) != singleArgument ||
		value.Arguments()[settings.FirstElement].Kind != shimast.KindIdentifier {
		return nil
	}

	object, isKnown := common.copies[value]
	if isKnown {
		return object
	}

	file, names := sourceFileOf(value), value.Arguments()[settings.FirstElement].Text()

	object = namedExports(file, names)
	if !common.hasHelpersOfESBuild(file, copyOfESBuild) || !onlyExports(file.AsNode(), names) {
		object = nil
	}

	common.copies[value] = object

	return object
}

// namedExports is the object in the only statement __export(names, { ... }) of a file,
// or nil.
func namedExports(file *shimast.SourceFile, names string) *shimast.Node {
	var objects []*shimast.Node

	for _, statement := range file.Statements.Nodes {
		if call := calledIn(statement, exportOfESBuild); call != nil && len(call.Arguments()) == argumentsOfStar &&
			hasName(call.Arguments()[settings.FirstElement], names) {
			objects = append(objects, call.Arguments()[settings.SecondArgument])
		}
	}

	if len(objects) != singleDeclaration ||
		objects[settings.FirstElement].Kind != shimast.KindObjectLiteralExpression {
		return nil
	}

	return objects[settings.FirstElement]
}

// calledIn is the call of a function with a name that a statement is, or nil.
func calledIn(statement *shimast.Node, name string) *shimast.Node {
	if statement.Kind != shimast.KindExpressionStatement ||
		statement.Expression().Kind != shimast.KindCallExpression ||
		!hasName(statement.Expression().Expression(), name) {
		return nil
	}

	return statement.Expression()
}

// onlyExports reports whether nothing but the helpers of esbuild gets the object with
// the names of the exports.
func onlyExports(node *shimast.Node, names string) bool {
	if hasName(node, names) {
		parent := node.Parent

		return parent.Kind == shimast.KindVariableDeclaration && parent.Name() == node && parent.Initializer() != nil &&
			withoutSpaces(parent.Initializer()) == "{}" ||
			parent.Kind == shimast.KindCallExpression && (hasName(parent.Expression(), exportOfESBuild) ||
				hasName(parent.Expression(), starOfESBuild) || hasName(parent.Expression(), copyOfESBuild))
	}

	return !node.ForEachChild(func(child *shimast.Node) bool { return !onlyExports(child, names) })
}

// gottenByHelper is the value of a property of an object, or what its arrow function
// gives when the object is the one of esbuild.
func gottenByHelper(property *shimast.Node) *shimast.Node {
	value := property.Initializer()
	if calledIn(property.Parent.Parent.Parent, exportOfESBuild) != nil && value.Kind == shimast.KindArrowFunction {
		return value.Body()
	}

	return value
}

// withoutSpaces is the text of a node without white space and trailing commas, which
// differ between the versions of a tool and after a formatter.
func withoutSpaces(node *shimast.Node) string {
	text := strings.Join(strings.Fields(nodeText(sourceFileOf(node), node)), "")

	return strings.NewReplacer(",}", "}", ",)", ")").Replace(text)
}

// commonExportsOf reads the exports of a CommonJS file.
func (analyzer *Analyzer) commonExportsOf(file *shimast.SourceFile) *commonExports {
	if known, isKnown := analyzer.common.exports[file]; isKnown {
		return known
	}

	exported := &commonExports{
		common: analyzer.common, members: map[string][]*shimast.Node{}, wholes: nil, stars: nil,
		unread: packageDoubt{location: "", reason: ""},
	}
	analyzer.common.exports[file] = exported

	if reason := analyzer.whyFileIsNotRead(file); reason != "" {
		exported.unread = packageDoubt{location: analyzer.relativeName(file), reason: reason}

		return exported
	}

	if unread := cmp.Or(analyzer.ownObject(file), exported.read(file.AsNode())); unread != nil {
		exported.unread = packageDoubt{
			location: analyzer.location(file, unread),
			reason:   "the use of " + nodeText(file, unread) + " is not known",
		}
	}

	return exported
}

// ownObject is the first declaration of a file that has the name Object, which the helpers
// and the definitions of exports mean as the one of JavaScript, or nil.
func (analyzer *Analyzer) ownObject(file *shimast.SourceFile) *shimast.Node {
	for _, name := range analyzer.usesIn(file).written[objectTypeName] {
		if !isNameOfMember(name) && !analyzer.isGlobalLibrary(name) {
			return name
		}
	}

	return nil
}

// read takes in every use of the exports in a node, and returns the first one whose
// form is not known.
func (exported *commonExports) read(node *shimast.Node) *shimast.Node {
	if exported.isHelper(node) || exported.isStar(node) || isBehindZero(node) {
		return nil
	}

	if !exported.isKnownUse(node) {
		return node
	}

	var unread *shimast.Node

	node.ForEachChild(func(child *shimast.Node) bool {
		unread = exported.read(child)

		return unread != nil
	})

	return unread
}

// isNeverRun reports whether code stands behind 0 &&, as in the statement that esbuild
// writes for Node.js, which finds the names of the exports in it without running it.
func isNeverRun(node *shimast.Node) bool {
	for ; node != nil; node = node.Parent {
		if isBehindZero(node) {
			return true
		}
	}

	return false
}

// isBehindZero reports whether a node is the right side of 0 &&.
func isBehindZero(node *shimast.Node) bool {
	if node.Parent == nil || node.Parent.Kind != shimast.KindBinaryExpression {
		return false
	}

	operation := node.Parent.AsBinaryExpression()

	return operation.OperatorToken.Kind == shimast.KindAmpersandAmpersandToken && operation.Right == node &&
		operation.Left.Kind == shimast.KindNumericLiteral && operation.Left.Text() == "0"
}

// isHelper reports whether a node declares a helper of TypeScript or esbuild.
func (*commonExports) isHelper(node *shimast.Node) bool {
	return node.Kind == shimast.KindVariableDeclaration && node.Name().Kind == shimast.KindIdentifier &&
		hasTextOfHelper(node)
}

// isStar takes in a statement that exports all names of a module again.
func (exported *commonExports) isStar(node *shimast.Node) bool {
	again := exported.common.againOf(node)
	if again == nil {
		return false
	}

	exported.stars = append(exported.stars, again)

	return true
}

// againOf is the module whose names a statement all exports again, or nil.
func (common *commonFiles) againOf(statement *shimast.Node) *shimast.Node {
	if statement.Kind != shimast.KindExpressionStatement || statement.Expression().Kind != shimast.KindCallExpression {
		return nil
	}

	switch arguments := statement.Expression().Arguments(); {
	case len(arguments) < argumentsOfStar:
		return againOfBabel(statement)
	case calledIn(statement, exportStarName) != nil:
		return common.againOfTypeScript(statement)
	case calledIn(statement, starOfESBuild) != nil && isCallOfStar(arguments) &&
		common.hasHelpersOfESBuild(sourceFileOf(statement), starOfESBuild):
		return arguments[settings.SecondArgument]
	default:
		return nil
	}
}

// againOfTypeScript is the module in a call such as __exportStar(require("./price"), exports),
// or nil.
func (common *commonFiles) againOfTypeScript(statement *shimast.Node) *shimast.Node {
	arguments := statement.Expression().Arguments()
	if !hasName(arguments[settings.SecondArgument], exportsName) ||
		!common.hasHelpers(sourceFileOf(statement), exportStarName, "__createBinding") {
		return nil
	}

	return arguments[settings.FirstElement]
}

// isCallOfStar reports whether the arguments are those that esbuild writes for __reExport:
// an object of the file, the module, and module.exports.
func isCallOfStar(arguments []*shimast.Node) bool {
	module := arguments[settings.SecondArgument]

	return arguments[settings.FirstElement].Kind == shimast.KindIdentifier &&
		(module.Kind == shimast.KindIdentifier || requiredName(module) != "") &&
		!slices.ContainsFunc(arguments[argumentsOfStar:], func(other *shimast.Node) bool {
			return !isExportsObject(other)
		})
}

// againOfBabel is the name of the module in the statement that Babel writes for
// export * from, or nil.
func againOfBabel(statement *shimast.Node) *shimast.Node {
	callee := statement.Expression().Expression()
	if callee.Kind != shimast.KindPropertyAccessExpression || callee.Name().Text() != forEachMethod ||
		callee.Expression().Kind != shimast.KindCallExpression ||
		len(callee.Expression().Arguments()) != singleArgument {
		return nil
	}

	module := callee.Expression().Arguments()[settings.FirstElement]
	if module.Kind != shimast.KindIdentifier {
		return nil
	}

	text := withoutSpaces(statement)
	if text != fmt.Sprintf(starOfBabel, module.Text(), "") &&
		text != fmt.Sprintf(starOfBabel, module.Text(), ownNamesOfBabel) {
		return nil
	}

	return module
}

// isKnownUse takes in a node that names exports, module or require, and reports whether
// its form is known. Every other node is.
func (exported *commonExports) isKnownUse(node *shimast.Node) bool {
	switch {
	case node.Kind == shimast.KindThisKeyword:
		return isReadOfOuterThis(node)
	case node.Kind != shimast.KindIdentifier || isNameOfMember(node):
		return true
	case node.Text() == argumentsName:
		return ownerOfThis(node) != nil
	case !slices.Contains([]string{exportsName, moduleName, requireName}, node.Text()):
		return true
	default:
		return !exported.common.analyzer.isOfRunner(node) || exported.isKnownVariable(node)
	}
}

// isKnownVariable takes in a use of a variable that the runner gives to the file.
func (exported *commonExports) isKnownVariable(node *shimast.Node) bool {
	switch node.Text() {
	case exportsName:
		return exported.isKnownObject(node)
	case moduleName:
		return exported.isKnownModule(node)
	default:
		return requiredName(node.Parent) != "" || isTypeQuestion(node)
	}
}

// isNameOfMember reports whether an identifier only names a member, as in
// options.module or { exports: 1 }.
func isNameOfMember(identifier *shimast.Node) bool {
	parent := identifier.Parent

	switch parent.Kind {
	case shimast.KindPropertyAccessExpression, shimast.KindPropertyAssignment, shimast.KindMethodDeclaration,
		shimast.KindPropertyDeclaration, shimast.KindGetAccessor, shimast.KindSetAccessor:
		return parent.Name() == identifier
	default:
		return false
	}
}

func isTypeQuestion(node *shimast.Node) bool {
	return node.Parent.Kind == shimast.KindTypeOfExpression
}

// isKnownModule takes in a use of module: module.exports, or typeof module.
func (exported *commonExports) isKnownModule(node *shimast.Node) bool {
	if isTypeQuestion(node) {
		return true
	}

	parent := node.Parent

	return parent.Kind == shimast.KindPropertyAccessExpression && parent.Expression() == node &&
		hasName(parent.Name(), exportsName) && exported.isKnownObject(parent)
}

// isKnownObject takes in a use of exports or module.exports.
func (exported *commonExports) isKnownObject(object *shimast.Node) bool {
	parent := object.Parent

	switch parent.Kind {
	case shimast.KindTypeOfExpression, shimast.KindExpressionStatement:
		return true
	case shimast.KindPropertyAccessExpression:
		return exported.isKnownMember(parent)
	case shimast.KindBinaryExpression:
		return exported.isKnownWhole(object)
	case shimast.KindCallExpression:
		return exported.isDefinition(parent, object)
	default:
		return false
	}
}

// isKnownMember takes in exports.name: a read, or an assignment that is no default value
// of a pattern.
func (exported *commonExports) isKnownMember(member *shimast.Node) bool {
	if isAssignedTarget(member) && !inAssignmentPattern(member) {
		name := member.Name().Text()
		exported.members[name] = append(exported.members[name], member.Parent.AsBinaryExpression().Right)

		return true
	}

	return !isWritten(member)
}

// isKnownWhole takes in module.exports = value, or exports in a chain such as
// exports = module.exports = value. What the assignment gives is another name of the
// exports, so nothing else gets it.
func (exported *commonExports) isKnownWhole(object *shimast.Node) bool {
	if !isAssignedTarget(object) || !losesValue(object.Parent) {
		return false
	}

	exported.wholes = append(exported.wholes, object.Parent.AsBinaryExpression().Right)

	return true
}

// isDefinition takes in Object.defineProperty(exports, "name", { ... }) with a value or
// a getter that only returns one.
func (exported *commonExports) isDefinition(call, object *shimast.Node) bool {
	callee, arguments := call.Expression(), call.Arguments()
	if call.Parent.Kind != shimast.KindExpressionStatement ||
		callee.Kind != shimast.KindPropertyAccessExpression || !hasName(callee.Expression(), objectTypeName) ||
		callee.Name().Text() != definePropertyMethod || len(arguments) != argumentsOfDefine ||
		arguments[settings.FirstElement] != object ||
		arguments[settings.SecondArgument].Kind != shimast.KindStringLiteral {
		return false
	}

	value := definedValue(arguments[argumentsOfDefine-singleArgument])
	if value == nil {
		return false
	}

	name := arguments[settings.SecondArgument].Text()
	exported.members[name] = append(exported.members[name], value)

	return true
}

// definedValue is the value in { value: price } or { get: function () { return price; } },
// or nil.
func definedValue(descriptor *shimast.Node) *shimast.Node {
	if descriptor.Kind != shimast.KindObjectLiteralExpression {
		return nil
	}

	var value *shimast.Node

	for _, property := range descriptor.Properties() {
		switch nameOfMember(property) {
		case "enumerable", "configurable", "writable":
		case valueName:
			if property.Kind != shimast.KindPropertyAssignment {
				return nil
			}

			value = property.Initializer()
		case readingTrap:
			value = gottenValue(property)
		default:
			return nil
		}
	}

	return value
}

// gottenValue is the only value that a getter gives, or nil.
func gottenValue(property *shimast.Node) *shimast.Node {
	getter := property
	if property.Kind == shimast.KindPropertyAssignment {
		getter = skipOuter(property.Initializer())
	}

	body := getter.Body()

	switch {
	case body == nil || !isPlainFunction(getter) || namesThis(body):
		return nil
	case body.Kind != shimast.KindBlock:
		return body
	case len(body.AsBlock().Statements.Nodes) != singleStatement:
		return nil
	default:
		only := body.AsBlock().Statements.Nodes[settings.FirstElement]
		if only.Kind != shimast.KindReturnStatement {
			return nil
		}

		return only.Expression()
	}
}

// ownerOfThis is the function or the class that gives this and arguments their value at
// a node, or nil at the top level of the file, where this is the exports. A name in
// brackets and a decorator of a member run outside of it.
func ownerOfThis(node *shimast.Node) *shimast.Node {
	for child, owner := node, node.Parent; owner != nil; child, owner = owner, owner.Parent {
		if child.Kind == shimast.KindComputedPropertyName || child.Kind == shimast.KindDecorator {
			owner = owner.Parent
		} else if givesThis(owner) {
			return owner
		}
	}

	return nil
}

func givesThis(owner *shimast.Node) bool {
	return shimast.IsFunctionLike(owner) && owner.Kind != shimast.KindArrowFunction ||
		owner.Kind == shimast.KindClassStaticBlockDeclaration || owner.Kind == shimast.KindPropertyDeclaration
}

func namesThis(node *shimast.Node) bool {
	return node.Kind == shimast.KindThisKeyword || node.ForEachChild(namesThis)
}

// isReadOfOuterThis reports whether this is no way to change the exports at the top level
// of a file: it belongs to a function, or it is only read, as in this && this.__exportStar.
// What a function does with its own this is asked by methodThatChanges.
func isReadOfOuterThis(node *shimast.Node) bool {
	if ownerOfThis(node) != nil {
		return true
	}

	member := uncastPlace(node).parent

	return !handsOn(node) && (member.Kind != shimast.KindPropertyAccessExpression || !isWritten(member))
}
