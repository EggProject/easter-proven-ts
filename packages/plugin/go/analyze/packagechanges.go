package analyze

import (
	"cmp"
	"path"
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// This file finds what can give a name of the exports of a CommonJS file another value
// from outside of the forms that packageexportforms.go reads: a write of a member with
// the same name, another file that gets the exports, a way to all loaded files, and a
// function of the exports that gets them as this (packagemethods.go).

// changesOfExports are the places that can change the exports of the files of a program.
type changesOfExports struct {
	// everywhere is a place that can change the exports of every file, or nil.
	everywhere *shimast.Node
	// written is a write of a member with each name.
	written map[string]*shimast.Node
	// ofFile is a use of the exports of each file that can change them.
	ofFile map[*shimast.SourceFile]*shimast.Node
	// given are the files whose exports a file gives as its own.
	given map[*shimast.SourceFile][]*shimast.SourceFile
	// methods is what was read about the functions that get the exports as this.
	methods *exportedMethods
}

// changeOfExports is a place outside of the known forms that can give a name of the
// exports of a file another value, or nil.
func (analyzer *Analyzer) changeOfExports(file *shimast.SourceFile, name string) *shimast.Node {
	changes := analyzer.readChangesOfExports()

	switch {
	case changes.everywhere != nil:
		return changes.everywhere
	case changes.written[name] != nil:
		return changes.written[name]
	case changes.ofFile[file] != nil:
		return changes.ofFile[file]
	default:
		return analyzer.methodThatChanges(file)
	}
}

// readChangesOfExports reads every file of the program, once.
func (analyzer *Analyzer) readChangesOfExports() *changesOfExports {
	if analyzer.common.changes != nil {
		return analyzer.common.changes
	}

	changes := &changesOfExports{
		everywhere: nil, written: map[string]*shimast.Node{}, ofFile: map[*shimast.SourceFile]*shimast.Node{},
		given: map[*shimast.SourceFile][]*shimast.SourceFile{}, methods: newExportedMethods(),
	}
	analyzer.common.changes = changes

	for _, file := range analyzer.program.SourceFiles() {
		if isStandardLibraryFile(file) {
			continue
		}

		if changes.everywhere == nil {
			changes.everywhere = analyzer.wayToEveryFile(file)
		}

		analyzer.readWrittenMembers(file)
		analyzer.readRequiredExports(file)
		analyzer.readImportedExports(file)
	}

	for _, file := range analyzer.program.SourceFiles() {
		changes.add(file, changes.ofFile[file])
	}

	return changes
}

// add notes a change of the exports of a file, which can be nil, for the files whose
// exports it gives as its own.
func (changes *changesOfExports) add(file *shimast.SourceFile, change *shimast.Node) {
	if change == nil {
		return
	}

	for _, given := range changes.given[file] {
		if changes.ofFile[given] == nil {
			changes.ofFile[given] = change
			changes.add(given, change)
		}
	}
}

func (analyzer *Analyzer) readWrittenMembers(file *shimast.SourceFile) {
	written := analyzer.common.changes.written

	for name, identifiers := range analyzer.identifiersOf(file) {
		if written[name] == nil {
			written[name] = firstWritten(identifiers)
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

// readRequiredExports finds the files whose exports a file takes with require and does
// more with than read a name.
func (analyzer *Analyzer) readRequiredExports(file *shimast.SourceFile) {
	changes := analyzer.common.changes

	for _, identifier := range analyzer.identifiersOf(file)[requireName] {
		call := identifier.Parent

		required := analyzer.requiredFile(call)
		if required == nil {
			continue
		}

		if isGivenWhole(call) {
			changes.given[file] = append(changes.given[file], required)
		} else if changes.ofFile[required] == nil && !analyzer.readsExports(call) {
			changes.ofFile[required] = call
		}
	}
}

// readImportedExports finds the CommonJS files whose exports an ES module, or a call of
// import, gets as an object. A name in braces gives only the value.
func (analyzer *Analyzer) readImportedExports(file *shimast.SourceFile) {
	changes := analyzer.common.changes

	for _, specifier := range file.Imports() {
		if requiredName(specifier.Parent) != "" || !isRelative(specifier.Text()) {
			continue
		}

		imported := analyzer.fileAt(file, specifier.Text())
		if imported != nil && isCommonModule(imported) && changes.ofFile[imported] == nil && givesObject(specifier) {
			changes.ofFile[imported] = specifier
		}
	}
}

// givesObject reports whether an import gives the object with the exports of a CommonJS
// file: the default import, the one with all names, import() and export from do.
func givesObject(specifier *shimast.Node) bool {
	if specifier.Parent.Kind != shimast.KindImportDeclaration {
		return true
	}

	return slices.ContainsFunc(importedNames(specifier), func(name importedName) bool {
		return name.exported == "" || name.exported == defaultExport
	})
}

// fileAt is the file of the program that a relative path in another file names, or nil.
func (analyzer *Analyzer) fileAt(file *shimast.SourceFile, specifier string) *shimast.SourceFile {
	name := analyzer.projectFiles.manifests.loadedFile(path.Join(path.Dir(string(file.FileName())), specifier))
	if name == "" {
		return nil
	}

	return analyzer.program.SourceFile(name)
}

// readsExports reports whether the exports that a call of require gives are only read.
func (analyzer *Analyzer) readsExports(call *shimast.Node) bool {
	placed := outerParent(call)

	switch parent := placed.parent; parent.Kind {
	case shimast.KindPropertyAccessExpression:
		return !isWritten(parent)
	case shimast.KindExpressionStatement:
		return true
	case shimast.KindCallExpression:
		return parent.Parent.Kind == shimast.KindExpressionStatement &&
			analyzer.common.againOf(parent.Parent) == placed.child
	case shimast.KindVariableDeclaration:
		return parent.Name().Kind != shimast.KindIdentifier || analyzer.nameOnlyReads(parent)
	default:
		return false
	}
}

// isGivenWhole reports whether a value becomes the exports of a file that does nothing
// else with them, as in module.exports = require("./price").
func isGivenWhole(value *shimast.Node) bool {
	placed := outerParent(value)
	if placed.parent.Kind != shimast.KindBinaryExpression {
		return false
	}

	assignment := placed.parent.AsBinaryExpression()
	if assignment.Right != placed.child || assignment.OperatorToken.Kind != shimast.KindEqualsToken ||
		!isExportsObject(assignment.Left) || !onlyReplacesExports(sourceFileOf(value).AsNode()) {
		return false
	}

	return placed.parent.Parent.Kind == shimast.KindExpressionStatement || isGivenWhole(placed.parent)
}

// onlyReplacesExports reports whether a file uses its exports only as the target of an
// assignment such as module.exports = value.
func onlyReplacesExports(node *shimast.Node) bool {
	if isExportsObject(node) && !isNameOfMember(node) {
		return isAssignedTarget(node) || isTypeQuestion(node)
	}

	if isNamed(node, moduleName) && !isNameOfMember(node) {
		return isTypeQuestion(node)
	}

	return !node.ForEachChild(func(child *shimast.Node) bool { return !onlyReplacesExports(child) })
}

// nameOnlyReads reports whether every use of a variable with the exports of a file reads
// a name of them.
func (analyzer *Analyzer) nameOnlyReads(declaration *shimast.Node) bool {
	return analyzer.everyUse(declaration, isReadOfExports)
}

// everyUse reports whether every use of a variable behind its declaration has a property.
func (analyzer *Analyzer) everyUse(declaration *shimast.Node, has func(use *shimast.Node) bool) bool {
	symbol := analyzer.checker.GetSymbolAtLocation(declaration.Name())

	return !slices.ContainsFunc(analyzer.identifiersOf(sourceFileOf(declaration))[declaration.Name().Text()],
		func(use *shimast.Node) bool {
			return use != declaration.Name() && !isNameOfMember(use) &&
				(analyzer.checker.GetSymbolAtLocation(use) == symbol ||
					use.Parent.Kind == shimast.KindShorthandPropertyAssignment) && !has(use)
		})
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

// wayToEveryFile is the first place of a file from which code can reach the exports of
// any other file, or nil: the list of the loaded files, a file with a computed name, and
// the methods that define a getter on the object before the point.
func (analyzer *Analyzer) wayToEveryFile(file *shimast.SourceFile) *shimast.Node {
	way := cmp.Or(
		analyzer.firstUse(file, "__defineGetter__", isQuestionAboutType),
		analyzer.firstUse(file, "__defineSetter__", isQuestionAboutType),
		analyzer.firstUse(file, functionObject, isQuestionAboutType),
		analyzer.firstUse(file, "process", readsHarmlessMember),
	)
	if way != nil || isEcmaScriptModule(file) {
		return cmp.Or(way, importOfModules(file))
	}

	return cmp.Or(importOfModules(file), analyzer.wayOutOfModule(file))
}

// importOfModules is the first import of the module of Node.js that loads files, or nil.
func importOfModules(file *shimast.SourceFile) *shimast.Node {
	for _, specifier := range file.Imports() {
		if strings.TrimPrefix(specifier.Text(), "node:") == moduleName {
			return specifier
		}
	}

	return nil
}

// firstUse is the first place of a file that names a value, or a member with its name, in
// another way than a harmless one, or nil.
func (analyzer *Analyzer) firstUse(
	file *shimast.SourceFile, name string, isHarmless func(use *shimast.Node) bool,
) *shimast.Node {
	uses := analyzer.identifiersOf(file)[name]

	found := slices.IndexFunc(uses, func(use *shimast.Node) bool {
		if !isNameOfMember(use) {
			return !isHarmless(use)
		}

		return use.Parent.Kind == shimast.KindPropertyAccessExpression && !isHarmless(use.Parent)
	})
	if found == notFound {
		return nil
	}

	return uses[found]
}

// isQuestionAboutType reports whether an operation only asks what a value is.
func isQuestionAboutType(use *shimast.Node) bool {
	parent := outerParent(use).parent

	switch parent.Kind {
	case shimast.KindTypeOfExpression, shimast.KindExpressionStatement, shimast.KindIfStatement:
		return true
	case shimast.KindBinaryExpression:
		operator := parent.AsBinaryExpression().OperatorToken.Kind

		return isComparison(operator) || operator == shimast.KindInstanceOfKeyword
	case shimast.KindPropertyAccessExpression:
		return slices.Contains([]string{nameMember, prototypeMember, lengthProperty}, parent.Name().Text())
	default:
		return false
	}
}

// readsHarmlessMember reports whether a use of the global object process reads a member
// that leads to no loaded file. The other members of Node.js, such as mainModule and
// getBuiltinModule, do.
func readsHarmlessMember(use *shimast.Node) bool {
	placed := outerParent(use)

	switch parent := placed.parent; parent.Kind {
	case shimast.KindPropertyAccessExpression:
		return slices.Contains(harmlessMembersOfProcess(), parent.Name().Text())
	case shimast.KindBinaryExpression:
		return parent.AsBinaryExpression().Left == placed.child &&
			parent.AsBinaryExpression().OperatorToken.Kind == shimast.KindAmpersandAmpersandToken ||
			isQuestionAboutType(use)
	case shimast.KindPrefixUnaryExpression:
		return true
	default:
		return isQuestionAboutType(use)
	}
}

// harmlessMembersOfProcess are members of the global object process of Node.js that give
// texts, numbers, streams and events (https://nodejs.org/api/process.html).
func harmlessMembersOfProcess() []string {
	return []string{
		"abort", "arch", "argv", "browser", "cpuUsage", "cwd", "emit", "emitWarning", "env", "execArgv", "execPath",
		"exit", "exitCode", "hrtime", "listeners", "memoryUsage", "nextTick", "off", "on", "once", "pid", "platform",
		"release", "removeListener", "stderr", "stdin", "stdout", "title", "type", "uptime", "version", "versions",
	}
}

// wayOutOfModule is the first place of a CommonJS file that uses what its runner gives
// it, or code in a text, to reach another file, or nil.
func (analyzer *Analyzer) wayOutOfModule(file *shimast.SourceFile) *shimast.Node {
	named := analyzer.identifiersOf(file)

	if len(named[evalFunction]) > settings.EmptyLength {
		return named[evalFunction][settings.FirstElement]
	}

	if found := slices.IndexFunc(named[argumentsName], isOfFile); found != notFound {
		return named[argumentsName][found]
	}

	uses := &usesOfModule{analyzer: analyzer, seen: map[*shimast.Node]bool{}}

	for _, use := range slices.Concat(named[moduleName], named[requireName]) {
		if !isNameOfMember(use) && !uses.reachesNoFile(use) {
			return use
		}
	}

	return nil
}

// isOfFile reports whether this or arguments belongs to the file, and to no function.
func isOfFile(node *shimast.Node) bool { return ownerOfThis(node) == nil && !isNameOfMember(node) }

// usesOfModule follows the uses of module and require.
type usesOfModule struct {
	analyzer *Analyzer
	// seen are the variables whose uses are followed, because the value of one can name
	// itself, as in var module = module || {}.
	seen map[*shimast.Node]bool
}

// reachesNoFile reports whether a use of module or require, or of a variable with one of
// them, leads to the exports of no other file of the package, but for a call such as
// require("./price"), which readRequiredExports reads.
func (uses *usesOfModule) reachesNoFile(use *shimast.Node) bool {
	placed := outerParent(use)

	switch parent := placed.parent; parent.Kind {
	case shimast.KindTypeOfExpression, shimast.KindExpressionStatement, shimast.KindPrefixUnaryExpression,
		shimast.KindIfStatement:
		return true
	case shimast.KindPropertyAccessExpression:
		return uses.memberReachesNoFile(parent)
	case shimast.KindBinaryExpression:
		return uses.operandReachesNoFile(parent, placed.child)
	case shimast.KindVariableDeclaration:
		return parent.Name().Kind == shimast.KindIdentifier && uses.variableReachesNoFile(parent)
	case shimast.KindCallExpression:
		return parent.Expression() == placed.child && uses.analyzer.loadsNoFile(parent)
	default:
		return false
	}
}

// variableReachesNoFile reports whether every use of a variable leads to no other file.
func (uses *usesOfModule) variableReachesNoFile(declaration *shimast.Node) bool {
	if uses.seen[declaration] {
		return true
	}

	uses.seen[declaration] = true

	return uses.analyzer.everyUse(declaration, uses.reachesNoFile)
}

// memberReachesNoFile reports whether a member of module or require leads to no other
// file.
func (uses *usesOfModule) memberReachesNoFile(member *shimast.Node) bool {
	switch member.Name().Text() {
	case exportsName, "id", "filename", "nodeType", "loaded", "hot", "path", "resolve":
		return true
	case requireName:
		return uses.reachesNoFile(member)
	case "main":
		return member.Parent.Kind == shimast.KindBinaryExpression &&
			isComparison(member.Parent.AsBinaryExpression().OperatorToken.Kind)
	default:
		return false
	}
}

// operandReachesNoFile reports whether an operation gives a boolean, or a value that
// leads to no other file.
func (uses *usesOfModule) operandReachesNoFile(operation, operand *shimast.Node) bool {
	expression := operation.AsBinaryExpression()

	switch operator := expression.OperatorToken.Kind; {
	case isComparison(operator):
		return true
	case operator == shimast.KindAmpersandAmpersandToken:
		return expression.Left == operand || uses.reachesNoFile(operation)
	case operator == shimast.KindBarBarToken:
		return uses.reachesNoFile(operation)
	default:
		return false
	}
}

// isComparison reports whether an operator asks whether two values are the same, also
// after a conversion.
func isComparison(operator shimast.Kind) bool {
	return isEquality(operator) || operator == shimast.KindEqualsEqualsToken ||
		operator == shimast.KindExclamationEqualsToken
}

// loadsNoFile reports whether a call of require, or of another name of it, gives the
// exports of no file of this package, or only reads them.
func (analyzer *Analyzer) loadsNoFile(call *shimast.Node) bool {
	name := requiredName(call)

	switch arguments := call.Arguments(); {
	case isRelative(name):
		return true
	case len(arguments) == singleArgument && arguments[settings.FirstElement].Kind == shimast.KindStringLiteral &&
		!isWithinPackage(sourceFileOf(call), arguments[settings.FirstElement].Text()):
		return true
	default:
		return analyzer.readsExports(call)
	}
}

func isRelative(specifier string) bool { return strings.HasPrefix(specifier, ".") }

// isWithinPackage reports whether a specifier names a file of the package in which it
// stands: a path, a name of "imports" in the package.json, or the package itself.
func isWithinPackage(file *shimast.SourceFile, specifier string) bool {
	own, _ := installedPackage(string(file.FileName()))

	return isRelative(specifier) || strings.HasPrefix(specifier, "/") ||
		strings.HasPrefix(specifier, "#") || specifier == own || strings.HasPrefix(specifier, own+"/")
}
