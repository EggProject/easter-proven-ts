package analyze

import (
	"path"
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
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

	for name, identifiers := range analyzer.usesIn(file).written {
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

	for _, identifier := range analyzer.usesIn(file).written[requireName] {
		call := identifier.Parent

		required := analyzer.requiredFile(call)
		switch {
		case required == nil || isNeverRun(call):
		case isGivenWhole(call):
			changes.given[file] = append(changes.given[file], required)
		case changes.ofFile[required] == nil && !analyzer.readsExports(call):
			changes.ofFile[required] = call
		default:
		}
	}
}

// readImportedExports finds the CommonJS files whose exports an ES module, or a call of
// import, gets as an object. A name in braces gives only the value.
func (analyzer *Analyzer) readImportedExports(file *shimast.SourceFile) {
	changes := analyzer.common.changes

	for _, specifier := range modulesOf(file) {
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
// file: the default import, the one with all names, import() and export from do. A name
// that is written as a text is not looked for among the names of a file.
func givesObject(specifier *shimast.Node) bool {
	if specifier.Parent.Kind != shimast.KindImportDeclaration {
		return true
	}

	return slices.ContainsFunc(importedNames(specifier), func(name importedName) bool {
		return name.exported == "" || name.exported == defaultExport ||
			name.identifier.Parent.PropertyName() != nil &&
				name.identifier.Parent.PropertyName().Kind != shimast.KindIdentifier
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
	placed := uncastPlace(call)

	switch parent := placed.parent; parent.Kind {
	case shimast.KindPropertyAccessExpression:
		return !isWritten(parent)
	case shimast.KindExpressionStatement:
		return true
	case shimast.KindCallExpression:
		return parent.Parent.Kind == shimast.KindExpressionStatement &&
			analyzer.common.againOf(parent.Parent) == placed.child
	case shimast.KindVariableDeclaration:
		return takesNames(parent.Name()) ||
			parent.Name().Kind == shimast.KindIdentifier && analyzer.nameOnlyReads(parent)
	default:
		return false
	}
}

// takesNames reports whether a pattern takes only names that stand there, as in
// { compare, price: priceOf }.
func takesNames(pattern *shimast.Node) bool {
	return pattern.Kind == shimast.KindObjectBindingPattern &&
		!slices.ContainsFunc(pattern.Elements(), func(element *shimast.Node) bool {
			return element.AsBindingElement().DotDotDotToken != nil ||
				element.PropertyName() != nil && element.PropertyName().Kind != shimast.KindIdentifier
		})
}

// isGivenWhole reports whether a value becomes the exports of a file that does nothing
// else with them, as in module.exports = require("./price").
func isGivenWhole(value *shimast.Node) bool {
	placed := uncastPlace(value)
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

	return !slices.ContainsFunc(analyzer.usesIn(sourceFileOf(declaration)).written[declaration.Name().Text()],
		func(use *shimast.Node) bool {
			return use != declaration.Name() && !isNameOfMember(use) &&
				(analyzer.checker.GetSymbolAtLocation(use) == symbol ||
					use.Parent.Kind == shimast.KindShorthandPropertyAssignment) && !has(use)
		})
}

// isReadOfExports reports whether a use of the exports of another file reads a name, or
// calls the exports.
func isReadOfExports(use *shimast.Node) bool {
	placed := uncastPlace(use)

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
