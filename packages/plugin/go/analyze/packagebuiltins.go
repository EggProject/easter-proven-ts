package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// The proof of a function of a package knows what the functions of JavaScript itself give.
// A file of the package can put another function in the place of one, as polyfills do. This
// file finds a use of a built-in object that can change it.

// provenBuiltIns are the objects and functions of JavaScript whose results the proofs know.
func provenBuiltIns() []string {
	return []string{
		mathObject, numberObject, "String", booleanObject, objectTypeName, isFiniteName, isNaNName, parseFloatName,
		parseIntegerName,
	}
}

// globalObjects are the names of the object that has them as its members.
func globalObjects() []string { return []string{"globalThis", "global", "window", "self"} }

// changeOfBuiltIns is the first place of a file that can change a function of JavaScript
// itself, or nil.
func (analyzer *Analyzer) changeOfBuiltIns(file *shimast.SourceFile) *shimast.Node {
	named := analyzer.identifiersOf(file)

	for _, name := range slices.Concat(provenBuiltIns(), globalObjects()) {
		found := slices.IndexFunc(named[name], func(use *shimast.Node) bool {
			return analyzer.isUseOfGlobal(use) && !isReadByKey(use) && !keepsBuiltIn(use)
		})
		if found != notFound {
			return named[name][found]
		}
	}

	prototypes := slices.Concat(named[prototypeMember], named["__proto__"])
	if found := slices.IndexFunc(prototypes, changesHiddenPrototype); found != notFound {
		return prototypes[found]
	}

	return nil
}

// isUseOfGlobal reports whether a name stands for a global value and for no variable of the
// file. The types of Node.js are not there, so global has no declaration.
func (analyzer *Analyzer) isUseOfGlobal(use *shimast.Node) bool {
	symbol := analyzer.checker.GetSymbolAtLocation(use)

	return !isNameOfMember(use) && (use.Parent.Kind == shimast.KindShorthandPropertyAssignment || symbol == nil ||
		len(symbol.Declarations()) == settings.EmptyLength || analyzer.isGlobalLibrary(use))
}

// keepsBuiltIn reports whether a use of a global object reads a member of it, calls it, or
// asks what it is. Everything else, such as Object.assign(Math, ...), can change it.
func keepsBuiltIn(use *shimast.Node) bool {
	member, first := outerMember(use), ""
	if member != use {
		first = outerParent(use).parent.Name().Text()
	}

	switch isGlobal := slices.Contains(globalObjects(), use.Text()); {
	case isWritten(member):
		return isGlobal && first != "" && !slices.Contains(provenBuiltIns(), first)
	case member != use && member.Name().Text() != prototypeMember:
		return !isGlobal || !slices.Contains(provenBuiltIns(), member.Name().Text()) || isOnlyUsed(member)
	default:
		return isOnlyUsed(member)
	}
}

// isReadByKey reports whether a use such as Math[method] reads a member whose name the
// program computes. It gives a function of the object, and no way to put another one there.
func isReadByKey(use *shimast.Node) bool {
	placed := outerParent(use)

	return placed.parent.Kind == shimast.KindElementAccessExpression && placed.parent.Expression() == placed.child &&
		!isWritten(placed.parent) && !slices.Contains(globalObjects(), use.Text())
}

// outerMember is the whole expression after a name, such as Math.abs for Math.
func outerMember(use *shimast.Node) *shimast.Node {
	member := use

	for placed := outerParent(member); placed.parent.Kind == shimast.KindPropertyAccessExpression &&
		placed.parent.Expression() == placed.child; placed = outerParent(member) {
		member = placed.parent
	}

	return member
}

// isOnlyUsed reports whether a value is called, taken as the class of another one, given to
// a method such as filter(Boolean), or compared.
func isOnlyUsed(use *shimast.Node) bool {
	placed := outerParent(use)

	switch parent := placed.parent; parent.Kind {
	case shimast.KindCallExpression:
		callee := parent.Expression()

		return callee == placed.child || callee.Kind == shimast.KindPropertyAccessExpression &&
			slices.Contains([]string{"map", "filter", "some", "every", "find"}, callee.Name().Text())
	case shimast.KindNewExpression:
		return parent.Expression() == placed.child
	case shimast.KindExpressionWithTypeArguments:
		return true
	default:
		return isQuestionAboutType(use)
	}
}

// changesHiddenPrototype reports whether a use of a prototype writes a member of it, where
// no name of a class or a function stands before it, as in "".constructor.prototype.trim =.
func changesHiddenPrototype(use *shimast.Node) bool {
	prototype := use.Parent
	if prototype.Kind != shimast.KindPropertyAccessExpression || prototype.Name() != use {
		return false
	}

	member := outerParent(prototype).parent

	return member.Kind == shimast.KindPropertyAccessExpression && isWritten(member) &&
		(use.Text() != prototypeMember || prototype.Expression().Kind != shimast.KindIdentifier)
}
