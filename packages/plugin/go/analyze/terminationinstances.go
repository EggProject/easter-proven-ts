package analyze

import (
	shimast "github.com/microsoft/typescript-go/shim/ast"
)

// isHiddenMember reports whether only the code of its class can reach a member. This
// is so for a name with #. The word private is only a rule of the type checker, and
// object["items"] goes around it
// (https://www.typescriptlang.org/docs/handbook/release-notes/typescript-3-8.html), so
// then no other code may ever hold an object of the class. A decorator gets access to
// every member.
func (analyzer *Analyzer) isHiddenMember(member *shimast.Node) bool {
	class := member.Parent
	if !isClass(class) || holdsDecorator(class) {
		return false
	}

	return member.Name().Kind == shimast.KindPrivateIdentifier ||
		member.ModifierFlags()&shimast.ModifierFlagsPrivate != noFlags && analyzer.hidesObjects(class)
}

// holdsDecorator reports whether a class or one of its members has a decorator.
func holdsDecorator(class *shimast.Node) bool {
	return hasPart(class, func(part *shimast.Node) bool { return part.Kind == shimast.KindDecorator })
}

// hasPart reports whether code has a node that is asked for, also in the functions
// that are written in it.
func hasPart(code *shimast.Node, asked func(node *shimast.Node) bool) bool {
	return code.ForEachChild(func(part *shimast.Node) bool { return asked(part) || hasPart(part, asked) })
}

// hidesObjects reports whether no code outside of a class ever gets one of its objects
// as a value: every object is made for a constant or for one call, and every use of the
// constant and of this names a member and calls it or reads it.
func (analyzer *Analyzer) hidesObjects(class *shimast.Node) bool {
	if hides, isKnown := analyzer.hiding[class]; isKnown {
		return hides
	}

	hides := class.Kind == shimast.KindClassDeclaration && class.Symbol() != nil && !analyzer.isVisibleOutside(class) &&
		extendedClass(class) == nil && len(class.Symbol().Declarations()) == singleDeclaration &&
		analyzer.everyMention(class.Symbol(), func(use *shimast.Node) bool {
			return use == class.Name() || use.Parent.Kind == shimast.KindTypeReference ||
				analyzer.makesHidden(use, class)
		}) && !analyzer.givesItself(class)

	analyzer.hiding[class] = hides

	return hides
}

// givesItself reports whether the code of a class uses this for anything but the name
// of a member.
func (analyzer *Analyzer) givesItself(class *shimast.Node) bool {
	return hasPart(class, func(part *shimast.Node) bool {
		return part.Kind == shimast.KindThisKeyword && !analyzer.namesMember(part, class)
	})
}

// makesHidden reports whether a mention of a class makes an object of it that only a
// constant of the same file holds, or that nothing holds.
func (analyzer *Analyzer) makesHidden(name, class *shimast.Node) bool {
	made := withOuter(name).Parent
	if made.Kind != shimast.KindNewExpression || skipOuter(made.Expression()) != name {
		return false
	}

	declaration := withOuter(made).Parent
	if declaration.Kind != shimast.KindVariableDeclaration {
		return analyzer.namesMember(made, class)
	}

	return isConstantDeclaration(declaration) && declaration.Name().Kind == shimast.KindIdentifier &&
		!analyzer.isVisibleOutside(declaration) &&
		analyzer.everyMention(declaration.Symbol(), func(use *shimast.Node) bool {
			return use == declaration.Name() || analyzer.namesMember(use, class)
		})
}

// namesMember reports whether an object stands in front of the name of a member that
// its class declares, and the member does not get the object as its this, unless it is
// a method of the class, whose code is known.
func (analyzer *Analyzer) namesMember(object, class *shimast.Node) bool {
	access := withOuter(object).Parent
	if access.Kind != shimast.KindPropertyAccessExpression || access.Expression() != withOuter(object) {
		return false
	}

	symbol := analyzer.checker.GetSymbolAtLocation(access.Name())
	if symbol == nil || symbol.ValueDeclaration() == nil || symbol.ValueDeclaration().Parent != class {
		return false
	}

	if symbol.ValueDeclaration().Kind == shimast.KindMethodDeclaration {
		call := callOf(access)

		return call != nil && call.Kind == shimast.KindCallExpression
	}

	return symbol.ValueDeclaration().Kind != shimast.KindParameter && callOf(access) == nil
}
