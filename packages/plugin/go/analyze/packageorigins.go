package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// This file finds the place that makes an object of a package. An object that a file makes
// itself is none of JavaScript, so the file can write every member of it.

// isOwnObject reports whether an expression can only be an object that this file makes, or
// the exports of a CommonJS file.
func (analyzer *Analyzer) isOwnObject(node *shimast.Node) bool {
	return analyzer.ownValue(node) != nil
}

// ownValue is the place that makes the object of an expression, or nil when the object can
// come from anywhere else.
func (analyzer *Analyzer) ownValue(node *shimast.Node) *shimast.Node {
	origin := analyzer.originOf(node)
	if analyzer.isMadeHere(origin) || origin.Kind == shimast.KindPropertyAccessExpression &&
		(isExportsObject(origin) && analyzer.isVariableOfNode(origin.Expression()) || analyzer.isOwnPrototype(origin)) {
		return origin
	}

	return nil
}

// originOf follows an expression through assignments, through the names that keep the value
// of their declaration, and through the exports of the files of the package. Everything on the
// way has the same origin, so that a long chain of names is followed once.
func (analyzer *Analyzer) originOf(node *shimast.Node) *shimast.Node {
	followed := map[*shimast.Node]bool{}
	node = skipOuter(node)

	for next := analyzer.nextOrigin(node); next != nil && !followed[node]; next = analyzer.nextOrigin(node) {
		followed[node] = true
		node = skipOuter(next)
	}

	for passed := range followed {
		if passed != node {
			analyzer.common.origins[passed] = node
		}
	}

	return node
}

// nextOrigin is the known origin of an expression, or the value that it takes from another
// place, or nil.
func (analyzer *Analyzer) nextOrigin(node *shimast.Node) *shimast.Node {
	if origin := analyzer.common.origins[node]; origin != nil {
		return origin
	}

	return analyzer.keptValue(node)
}

// keptValue is the value that an expression takes from another place, or nil.
func (analyzer *Analyzer) keptValue(node *shimast.Node) *shimast.Node {
	switch node.Kind {
	case shimast.KindBinaryExpression:
		if assignment := node.AsBinaryExpression(); assignment.OperatorToken.Kind == shimast.KindEqualsToken {
			return assignment.Right
		}

		return nil
	case shimast.KindPropertyAccessExpression:
		if file := analyzer.requiredFile(node.Expression()); file != nil {
			return analyzer.exportedValue(file, node.Name().Text())
		}

		return nil
	case shimast.KindIdentifier:
		return analyzer.valueOfName(node)
	default:
		return nil
	}
}

// valueOfName is what the declaration of a name gives it, when it has no other value.
func (analyzer *Analyzer) valueOfName(name *shimast.Node) *shimast.Node {
	symbol := analyzer.checker.GetSymbolAtLocation(name)
	if symbol != nil && symbol.Flags()&shimast.SymbolFlagsAlias != noFlags {
		symbol = analyzer.checker.SkipAlias(symbol)
	}

	if symbol == nil || len(symbol.Declarations()) != singleDeclaration {
		return nil
	}

	declaration := symbol.Declarations()[settings.FirstElement]
	if isStandardLibraryFile(sourceFileOf(declaration)) || analyzer.common.isAssignedAgain(declaration) {
		return nil
	}

	switch declaration.Kind {
	case shimast.KindFunctionDeclaration, shimast.KindClassDeclaration:
		return declaration
	case shimast.KindVariableDeclaration:
		return declaration.Initializer()
	default:
		return nil
	}
}

// exportedValue is the one value that a CommonJS file gives a name of its exports, or nil.
// A tool writes void 0 first. A file with a form that is not read, or with another value in
// the place of all its exports, can give the name every value.
func (analyzer *Analyzer) exportedValue(file *shimast.SourceFile, name string) *shimast.Node {
	exported := analyzer.commonExportsOf(file)
	if exported.unread.reason != "" || len(exported.wholes)+len(exported.stars) > settings.EmptyLength {
		return nil
	}

	values := slices.DeleteFunc(slices.Clone(exported.members[name]), func(value *shimast.Node) bool {
		return value.Kind == shimast.KindVoidExpression
	})

	if len(values) != singleDeclaration || analyzer.changeOfExports(file, name) != nil {
		return nil
	}

	return values[settings.FirstElement]
}

// isVariableOfNode reports whether exports or module is the variable that Node.js gives a
// CommonJS file, and no parameter of a function around it. The checker declares it where
// the file writes a member of it.
func (analyzer *Analyzer) isVariableOfNode(name *shimast.Node) bool {
	symbol := analyzer.checker.GetSymbolAtLocation(name)
	written := []shimast.Kind{
		shimast.KindSourceFile, shimast.KindPropertyAccessExpression, shimast.KindBinaryExpression,
		shimast.KindCallExpression,
	}

	return symbol == nil || !slices.ContainsFunc(symbol.Declarations(), func(declaration *shimast.Node) bool {
		return !slices.Contains(written, declaration.Kind)
	})
}

// isMadeHere reports whether an expression, or a declaration, makes a new object, or is the
// exports.
func (analyzer *Analyzer) isMadeHere(node *shimast.Node) bool {
	switch node.Kind {
	case shimast.KindObjectLiteralExpression, shimast.KindArrayLiteralExpression:
		return true
	case shimast.KindIdentifier:
		return node.Text() == exportsName && analyzer.isVariableOfNode(node)
	case shimast.KindThisKeyword:
		return isOwnThis(node)
	case shimast.KindNewExpression, shimast.KindCallExpression:
		return analyzer.givesNewObject(node)
	default:
		return isClassOrFunction(node)
	}
}

func isClassOrFunction(node *shimast.Node) bool {
	return isWrittenFunction(node) || node.Kind == shimast.KindClassExpression ||
		node.Kind == shimast.KindClassDeclaration
}

// givesNewObject reports whether a call is Object.create, or makes an object of a class of
// JavaScript. new Object gives back the object that it gets, and a Proxy writes into
// another one.
func (analyzer *Analyzer) givesNewObject(call *shimast.Node) bool {
	callee := call.Expression()
	if call.Kind == shimast.KindNewExpression {
		return callee.Kind == shimast.KindIdentifier && analyzer.isGlobalLibrary(callee) &&
			!slices.Contains(writerOwners(), callee.Text())
	}

	return callee.Kind == shimast.KindPropertyAccessExpression && isNamed(callee.Name(), createMethod) &&
		isNamed(callee.Expression(), objectTypeName) && analyzer.isUseOfGlobal(callee.Expression())
}

// isOwnPrototype reports whether a node is the prototype of a function or a class of the
// file, and no line of the file gives another object as a prototype.
func (analyzer *Analyzer) isOwnPrototype(node *shimast.Node) bool {
	return node.Name().Text() == prototypeMember && node.Expression().Kind == shimast.KindIdentifier &&
		analyzer.isOwnObject(node.Expression()) &&
		!analyzer.givesForeignPrototype(sourceFileOf(node))
}

// givesForeignPrototype reports whether a file gives a function a prototype that it does not
// make.
func (analyzer *Analyzer) givesForeignPrototype(file *shimast.SourceFile) bool {
	foreign, isKnown := analyzer.common.foreign[file]
	if !isKnown {
		foreign = slices.ContainsFunc(analyzer.usesIn(file).written[prototypeMember], analyzer.isForeignPrototype)
		analyzer.common.foreign[file] = foreign
	}

	return foreign
}

// isForeignPrototype reports whether a use of the name prototype gives a function an object
// that the file does not make.
func (analyzer *Analyzer) isForeignPrototype(use *shimast.Node) bool {
	member := use.Parent
	if !isAccess(member) {
		// As in Object.assign(Price, { prototype: other }).
		return true
	}

	if !isWritten(member) {
		return false
	}

	assignment := uncastPlace(member).parent

	return assignment.Kind != shimast.KindBinaryExpression ||
		!analyzer.isMadeHere(analyzer.originOf(assignment.AsBinaryExpression().Right))
}

// isOwnThis reports whether this is the object that new makes for a class that extends no
// other one, a class, or the exports of a CommonJS file.
func isOwnThis(node *shimast.Node) bool {
	switch owner := ownerOfThis(node); {
	case owner == nil:
		return !isEcmaScriptModule(sourceFileOf(node))
	case owner.Kind == shimast.KindConstructor, owner.Kind == shimast.KindPropertyDeclaration:
		return extendedBy(owner.Parent) == nil
	default:
		return owner.Kind == shimast.KindClassStaticBlockDeclaration
	}
}
