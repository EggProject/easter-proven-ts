package analyze

import (
	"fmt"
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// commonFiles is what was read of the CommonJS files of a program.
type commonFiles struct {
	exports map[*shimast.SourceFile]*commonExports
	// required are the files that the calls of require give, or nil.
	required map[*shimast.Node]*shimast.SourceFile
	// assigned are the names that each file assigns after their declaration.
	assigned map[*shimast.SourceFile]map[string]bool
	// written is a write of a member with each name, and changes a use of the exports of
	// each file that can change them; nil until they are read.
	written map[string]*shimast.Node
	changes map[*shimast.SourceFile]*shimast.Node
}

func newCommonFiles() *commonFiles {
	return &commonFiles{
		exports: map[*shimast.SourceFile]*commonExports{}, required: map[*shimast.Node]*shimast.SourceFile{},
		assigned: map[*shimast.SourceFile]map[string]bool{}, written: nil, changes: nil,
	}
}

// assignedIn are the names that a file assigns after their declaration.
func (common *commonFiles) assignedIn(file *shimast.SourceFile) map[string]bool {
	known, isKnown := common.assigned[file]
	if !isKnown {
		known = namesAssignedAnywhere(file.Statements.Nodes)
		common.assigned[file] = known
	}

	return known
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
func hasHelpers(file *shimast.SourceFile, names ...string) bool {
	declared := map[string]int{}

	for _, statement := range file.Statements.Nodes {
		countHelpers(declared, statement)
	}

	assigned := namesAssignedAnywhere(file.Statements.Nodes)

	return !slices.ContainsFunc(names, func(name string) bool {
		return declared[name] != singleDeclaration || assigned[name]
	})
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

func hasHelpersOfESBuild(file *shimast.SourceFile, name string) bool {
	return hasHelpers(file, name, "__defProp", "__getOwnPropDesc", "__getOwnPropNames", "__hasOwnProp", "__copyProps",
		exportOfESBuild)
}

// copiedExports is the object with the names of the exports in what esbuild writes for
// an ES module: __export(names, { priceOf: () => priceOf }) and
// module.exports = __toCommonJS(names); nil for any other value.
func copiedExports(value *shimast.Node) *shimast.Node {
	if value.Kind != shimast.KindCallExpression || !isNamed(value.Expression(), copyOfESBuild) ||
		len(value.Arguments()) != singleArgument ||
		value.Arguments()[settings.FirstElement].Kind != shimast.KindIdentifier {
		return nil
	}

	file, names := sourceFileOf(value), value.Arguments()[settings.FirstElement].Text()

	object := namedExports(file, names)
	if object == nil || !hasHelpersOfESBuild(file, copyOfESBuild) || !onlyExports(file.AsNode(), names) {
		return nil
	}

	return object
}

// namedExports is the object in the only statement __export(names, { ... }) of a file,
// or nil.
func namedExports(file *shimast.SourceFile, names string) *shimast.Node {
	var objects []*shimast.Node

	for _, statement := range file.Statements.Nodes {
		if call := calledIn(statement, exportOfESBuild); call != nil && len(call.Arguments()) == argumentsOfStar &&
			isNamed(call.Arguments()[settings.FirstElement], names) {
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
		!isNamed(statement.Expression().Expression(), name) {
		return nil
	}

	return statement.Expression()
}

// onlyExports reports whether nothing but the helpers of esbuild gets the object with
// the names of the exports.
func onlyExports(node *shimast.Node, names string) bool {
	if isNamed(node, names) {
		parent := node.Parent

		return parent.Kind == shimast.KindVariableDeclaration && parent.Name() == node && parent.Initializer() != nil &&
			withoutSpaces(parent.Initializer()) == "{}" ||
			parent.Kind == shimast.KindCallExpression && (isNamed(parent.Expression(), exportOfESBuild) ||
				isNamed(parent.Expression(), starOfESBuild) || isNamed(parent.Expression(), copyOfESBuild))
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
		members: map[string][]*shimast.Node{}, wholes: nil, stars: nil, unread: packageDoubt{location: "", reason: ""},
	}
	analyzer.common.exports[file] = exported

	if reason := analyzer.whyFileIsNotRead(file); reason != "" {
		exported.unread = packageDoubt{location: analyzer.relativeName(file), reason: reason}

		return exported
	}

	if unread := exported.read(file.AsNode()); unread != nil {
		exported.unread = packageDoubt{
			location: analyzer.location(file, unread),
			reason:   "the use of " + nodeText(file, unread) + " is not known",
		}
	}

	return exported
}

// read takes in every use of the exports in a node, and returns the first one whose
// form is not known.
func (exported *commonExports) read(node *shimast.Node) *shimast.Node {
	if exported.isHelper(node) || exported.isStar(node) {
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

// isHelper reports whether a node declares a helper of TypeScript for export * from.
func (*commonExports) isHelper(node *shimast.Node) bool {
	return node.Kind == shimast.KindVariableDeclaration && node.Name().Kind == shimast.KindIdentifier &&
		hasTextOfHelper(node)
}

// isStar takes in a statement that exports all names of a module again.
func (exported *commonExports) isStar(node *shimast.Node) bool {
	again := againOf(node)
	if again == nil {
		return false
	}

	exported.stars = append(exported.stars, again)

	return true
}

// againOf is the module whose names a statement all exports again, or nil.
func againOf(statement *shimast.Node) *shimast.Node {
	if statement.Kind != shimast.KindExpressionStatement || statement.Expression().Kind != shimast.KindCallExpression {
		return nil
	}

	switch arguments := statement.Expression().Arguments(); {
	case len(arguments) < argumentsOfStar:
		return againOfBabel(statement)
	case calledIn(statement, exportStarName) != nil && isNamed(arguments[settings.SecondArgument], exportsName) &&
		hasHelpers(sourceFileOf(statement), exportStarName, "__createBinding"):
		return arguments[settings.FirstElement]
	case calledIn(statement, starOfESBuild) != nil &&
		hasHelpersOfESBuild(sourceFileOf(statement), starOfESBuild):
		return arguments[settings.SecondArgument]
	default:
		return nil
	}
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
	case node.Text() == exportsName:
		return exported.isKnownObject(node)
	case node.Text() == moduleName:
		return exported.isKnownModule(node)
	case node.Text() == requireName:
		return requiredName(node.Parent) != "" || isTypeQuestion(node)
	case node.Text() == "arguments":
		return ownerOfThis(node) != nil
	default:
		return true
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
		isNamed(parent.Name(), exportsName) && exported.isKnownObject(parent)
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

// isKnownMember takes in exports.name: a read, or an assignment.
func (exported *commonExports) isKnownMember(member *shimast.Node) bool {
	if isAssignedTarget(member) {
		name := member.Name().Text()
		exported.members[name] = append(exported.members[name], member.Parent.AsBinaryExpression().Right)

		return true
	}

	return !isWritten(member)
}

// isKnownWhole takes in module.exports = value, or exports in a chain such as
// exports = module.exports = value.
func (exported *commonExports) isKnownWhole(object *shimast.Node) bool {
	if !isAssignedTarget(object) {
		return false
	}

	exported.wholes = append(exported.wholes, object.Parent.AsBinaryExpression().Right)

	return true
}

// isDefinition takes in Object.defineProperty(exports, "name", { ... }) with a value or
// a getter that only returns one.
func (exported *commonExports) isDefinition(call, object *shimast.Node) bool {
	callee, arguments := call.Expression(), call.Arguments()
	if callee.Kind != shimast.KindPropertyAccessExpression || !isNamed(callee.Expression(), objectName) ||
		callee.Name().Text() != definePropertyKey || len(arguments) != argumentsOfDefine ||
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
	case body == nil || !isPlainFunction(getter):
		return nil
	case body.Kind != shimast.KindBlock:
		return body
	case len(body.AsBlock().Statements.Nodes) != singleArgument:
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
// a node, or nil at the top level of the file, where this is the exports.
func ownerOfThis(node *shimast.Node) *shimast.Node {
	for owner := enclosingFunction(node); owner != nil; owner = enclosingFunction(owner) {
		if owner.Kind != shimast.KindArrowFunction {
			return owner
		}
	}

	return nil
}

// isReadOfOuterThis reports whether this is no way to change the exports: it belongs to
// a function, or it is only read, as in this && this.__exportStar.
func isReadOfOuterThis(node *shimast.Node) bool {
	parent := node.Parent

	switch {
	case ownerOfThis(node) != nil:
		return parent.Kind != shimast.KindElementAccessExpression || parent.Expression() != node || !isWritten(parent)
	case parent.Kind == shimast.KindPropertyAccessExpression:
		return !isWritten(parent)
	case parent.Kind == shimast.KindBinaryExpression:
		return parent.AsBinaryExpression().OperatorToken.Kind == shimast.KindAmpersandAmpersandToken &&
			parent.AsBinaryExpression().Left == node
	default:
		return false
	}
}

// changeOfExports is a place outside of the known forms that can give a name of the
// exports of a file another value, or nil: a write of a member with the same name of any
// object, or a use of the exports in another file that does more than read a name.
func (analyzer *Analyzer) changeOfExports(file *shimast.SourceFile, name string) *shimast.Node {
	common := analyzer.common
	if common.changes == nil {
		analyzer.readChangesOfExports()
	}

	if member := common.written[name]; member != nil {
		return member
	}

	return common.changes[file]
}

// readChangesOfExports finds the first write of every member that belongs to no exports
// of its own file, and for every file the first use of its exports in another file that
// does more than read a name.
func (analyzer *Analyzer) readChangesOfExports() {
	common := analyzer.common
	common.written, common.changes = map[string]*shimast.Node{}, map[*shimast.SourceFile]*shimast.Node{}

	for _, file := range analyzer.program.SourceFiles() {
		if !isStandardLibraryFile(file) {
			analyzer.readWrittenMembers(file)
			analyzer.readOtherUsesOfExports(file)
		}
	}
}

func (analyzer *Analyzer) readWrittenMembers(file *shimast.SourceFile) {
	written := analyzer.common.written

	for name, identifiers := range analyzer.identifiersOf(file) {
		if written[name] == nil {
			written[name] = firstWritten(identifiers)
		}
	}
}

func (analyzer *Analyzer) readOtherUsesOfExports(file *shimast.SourceFile) {
	changes := analyzer.common.changes

	for _, identifier := range analyzer.identifiersOf(file)[requireName] {
		call := identifier.Parent

		required := analyzer.requiredFile(call)
		if required != nil && changes[required] == nil && !analyzer.readsExports(call) {
			changes[required] = call
		}
	}
}

// firstWritten is the first member that one of some names writes, or nil.
func firstWritten(names []*shimast.Node) *shimast.Node {
	for _, name := range names {
		if isWrittenMember(name.Parent, name) {
			return name.Parent
		}
	}

	return nil
}

func isWrittenMember(member, name *shimast.Node) bool {
	return member.Kind == shimast.KindPropertyAccessExpression && member.Name() == name && isWritten(member) &&
		!isExportsObject(member.Expression())
}

func isExportsObject(node *shimast.Node) bool {
	return isNamed(node, exportsName) || node.Kind == shimast.KindPropertyAccessExpression &&
		isNamed(node.Expression(), moduleName) && isNamed(node.Name(), exportsName)
}

// readsExports reports whether the exports that a call of require gives are only read.
func (analyzer *Analyzer) readsExports(call *shimast.Node) bool {
	placed := outerParent(call)

	switch parent := placed.parent; parent.Kind {
	case shimast.KindPropertyAccessExpression:
		return !isWritten(parent)
	case shimast.KindExpressionStatement:
		return true
	case shimast.KindBinaryExpression:
		return isAssignedWhole(parent, placed.child)
	case shimast.KindCallExpression:
		return parent.Parent.Kind == shimast.KindExpressionStatement && againOf(parent.Parent) == placed.child
	case shimast.KindVariableDeclaration:
		return parent.Name().Kind != shimast.KindIdentifier || analyzer.nameOnlyReads(parent)
	default:
		return false
	}
}

// isAssignedWhole reports whether a value becomes module.exports of a file that adds
// nothing to it.
func isAssignedWhole(assignment, value *shimast.Node) bool {
	expression := assignment.AsBinaryExpression()

	return expression.Right == value && expression.OperatorToken.Kind == shimast.KindEqualsToken &&
		isExportsObject(expression.Left) && !namesItself(sourceFileOf(assignment).AsNode(), definePropertyKey)
}

// nameOnlyReads reports whether every use of a variable with the exports of a file reads
// a name of them.
func (analyzer *Analyzer) nameOnlyReads(declaration *shimast.Node) bool {
	symbol := analyzer.checker.GetSymbolAtLocation(declaration.Name())

	for _, use := range analyzer.identifiersOf(sourceFileOf(declaration))[declaration.Name().Text()] {
		if use == declaration.Name() || isNameOfMember(use) || analyzer.checker.GetSymbolAtLocation(use) != symbol {
			continue
		}

		if !isReadOfExports(use) {
			return false
		}
	}

	return true
}

// isReadOfExports reports whether a use of the exports of another file reads a name, or
// calls the exports.
func isReadOfExports(use *shimast.Node) bool {
	placed := outerParent(use)

	switch parent := placed.parent; parent.Kind {
	case shimast.KindPropertyAccessExpression:
		return !isWritten(parent)
	case shimast.KindCallExpression, shimast.KindNewExpression:
		return parent.Expression() == placed.child || isInStarOfBabel(use)
	default:
		return isInStarOfBabel(use)
	}
}

// isInStarOfBabel reports whether a node stands in the statement that Babel writes for
// export * from.
func isInStarOfBabel(node *shimast.Node) bool {
	for current := node; current != nil; current = current.Parent {
		if current.Kind == shimast.KindExpressionStatement && current.Expression().Kind == shimast.KindCallExpression &&
			againOfBabel(current) != nil {
			return true
		}
	}

	return false
}
