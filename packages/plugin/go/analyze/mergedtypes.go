package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// Where several values meet, in a list, behind a condition or as arguments for one type
// parameter, TypeScript keeps one type for those that are built alike. An Item { price: number }
// and a Good { price: PositiveNumber } are alike for it: [good, item] is a Good[] or an Item[],
// and neither says that the other is in the list. The inferred type of such an expression shows
// no condition, so it is asked here first whether types can have met in it.

// showsType reports whether the type that TypeScript infers for an expression is that of
// everything its value can be made of. Where nothing has a condition, none can be lost.
func (analyzer *Analyzer) showsType(expression *shimast.Node) bool {
	if known, found := analyzer.shownTypes[expression]; found {
		return known
	}

	// A variable can be read from itself.
	analyzer.shownTypes[expression] = false
	analyzer.shownTypes[expression] = outerAssertion(expression) != nil ||
		!mayBeObject(analyzer.checker.GetTypeAtLocation(expression)) ||
		analyzer.partsShow(skipOuter(expression)) || !analyzer.containsContract(expression)

	return analyzer.shownTypes[expression]
}

func (analyzer *Analyzer) partsShow(expression *shimast.Node) bool {
	switch expression.Kind {
	case shimast.KindIdentifier:
		return analyzer.declarationShows(analyzer.valueSymbol(expression))
	case shimast.KindPropertyAccessExpression:
		return analyzer.showsType(expression.Expression()) &&
			analyzer.declarationShows(analyzer.valueSymbol(expression.Name()))
	case shimast.KindObjectLiteralExpression:
		return analyzer.literalShows(expression)
	case shimast.KindCallExpression:
		return analyzer.callShows(expression)
	case shimast.KindNewExpression:
		return analyzer.constructionShows(expression)
	case shimast.KindArrowFunction, shimast.KindFunctionExpression, shimast.KindClassExpression:
		return true
	default:
		met, meets := meetingIn(expression)

		return meets && analyzer.keepsEach(met)
	}
}

// meetingIn are the expressions whose types meet in a list or behind an operator, and false for
// another expression.
func meetingIn(expression *shimast.Node) ([]*shimast.Node, bool) {
	switch expression.Kind {
	case shimast.KindArrayLiteralExpression:
		return expression.Elements(), true
	case shimast.KindConditionalExpression:
		conditional := expression.AsConditionalExpression()

		return []*shimast.Node{conditional.WhenTrue, conditional.WhenFalse}, true
	case shimast.KindBinaryExpression:
		binary := expression.AsBinaryExpression()

		return []*shimast.Node{binary.Left, binary.Right}, true
	default:
		return nil, false
	}
}

// keepsEach reports whether the type of a value made of several others keeps the type of each:
// no two of them are so alike that TypeScript can leave one out.
func (analyzer *Analyzer) keepsEach(expressions []*shimast.Node) bool {
	var met []*shimchecker.Type

	return all(expressions, func(expression *shimast.Node) bool {
		return analyzer.showsType(spreadOr(expression)) &&
			all(analyzer.givenParts(expression), func(part *shimchecker.Type) bool {
				if !mayBeObject(part) || slices.Contains(met, part) {
					return true
				}

				met = append(met, part)

				return !slices.ContainsFunc(met[:len(met)-singleMember], func(other *shimchecker.Type) bool {
					return analyzer.areAlike(part, other)
				})
			})
	})
}

func (analyzer *Analyzer) areAlike(first, second *shimchecker.Type) bool {
	return analyzer.checker.IsTypeAssignableTo(first, second) || analyzer.checker.IsTypeAssignableTo(second, first)
}

// givenParts are the types that an expression adds to a list or a union. A spread adds those of
// the elements.
func (analyzer *Analyzer) givenParts(expression *shimast.Node) []*shimchecker.Type {
	given := analyzer.checker.GetTypeAtLocation(spreadOr(expression))
	if !isSpread(expression) {
		return typeParts(given)
	}

	var parts []*shimchecker.Type
	for _, element := range analyzer.typeArguments(given) {
		parts = append(parts, typeParts(element)...)
	}

	return parts
}

// literalShows is showsType for an object literal. A spread meets the fields beside it.
func (analyzer *Analyzer) literalShows(literal *shimast.Node) bool {
	return all(literal.Properties(), func(property *shimast.Node) bool {
		switch property.Kind {
		case shimast.KindPropertyAssignment:
			return analyzer.showsType(property.Initializer())
		case shimast.KindShorthandPropertyAssignment:
			return analyzer.showsType(property.Name())
		case shimast.KindSpreadAssignment:
			return len(literal.Properties()) == singleMember && analyzer.showsType(property.Expression())
		default:
			return true
		}
	})
}

// callShows is showsType for a call: a function of the project without type parameters gives
// what it declares. A type parameter can stand for the types of several arguments, unless the only
// parameter is of that type.
func (analyzer *Analyzer) callShows(call *shimast.Node) bool {
	declaration := analyzer.checker.GetResolvedSignature(call).Declaration()

	if declaration == nil || !analyzer.projectFiles.has(sourceFileOf(declaration)) || declaration.Type() == nil {
		return false
	}

	if len(declaration.TypeParameters()) == settings.EmptyLength {
		return analyzer.showsType(call.Expression())
	}

	return len(call.Arguments()) == singleArgument && !isSpread(call.Arguments()[settings.FirstArgument]) &&
		analyzer.showsType(call.Arguments()[settings.FirstArgument]) && analyzer.takesOneValue(declaration)
}

// takesOneValue reports whether a function has one parameter, whose type is its type parameter.
func (analyzer *Analyzer) takesOneValue(declaration *shimast.Node) bool {
	parameters := declaration.Parameters()
	if len(parameters) != singleArgument || len(declaration.TypeParameters()) != singleMember {
		return false
	}

	written := parameters[settings.FirstElement].Type()

	return written != nil && written.Kind == shimast.KindTypeReference &&
		resolveTypeSymbol(analyzer.checker, referencedName(written)) ==
			declaration.TypeParameters()[settings.FirstElement].Symbol()
}

// constructionShows is showsType for new. The arguments say what the type parameters of a
// class stand for, unless type arguments are written.
func (analyzer *Analyzer) constructionShows(made *shimast.Node) bool {
	class := analyzer.classNamed(skipOuter(made.Expression()))

	return class != nil && len(class.TypeParameters()) == settings.EmptyLength ||
		len(made.TypeArguments()) > settings.EmptyLength || analyzer.keepsEach(made.Arguments())
}

// declarationShows is showsType for what a name stands for. The type of a variable that is
// assigned again is that of its first value, and says nothing about the others.
func (analyzer *Analyzer) declarationShows(symbol *shimast.Symbol) bool {
	if symbol == nil || symbol.ValueDeclaration() == nil {
		return false
	}

	declaration := symbol.ValueDeclaration()

	switch declaration.Kind {
	case shimast.KindVariableDeclaration, shimast.KindPropertyDeclaration, shimast.KindParameter,
		shimast.KindPropertySignature, shimast.KindGetAccessor:
		return declaration.Type() != nil || analyzer.initialShows(declaration)
	case shimast.KindPropertyAssignment:
		return analyzer.showsType(declaration.Initializer())
	case shimast.KindShorthandPropertyAssignment:
		return analyzer.showsType(declaration.Name())
	case shimast.KindModuleDeclaration, shimast.KindEnumDeclaration:
		return true
	default:
		return shimast.IsFunctionLike(declaration) || isClassLike(declaration)
	}
}

// initialShows is declarationShows for a constant or a field of a class without an annotation.
func (analyzer *Analyzer) initialShows(declaration *shimast.Node) bool {
	return (declaration.Kind == shimast.KindPropertyDeclaration ||
		declaration.Kind == shimast.KindVariableDeclaration && isConstantDeclaration(declaration)) &&
		declaration.Initializer() != nil && analyzer.showsType(declaration.Initializer())
}

// showsNamedValue is showsType for the value that a type names: typeof prices, or the
// constructor in an extends clause. The members of a namespace or a module are asked one by one
// (inferredPart).
func (analyzer *Analyzer) showsNamedValue(typeNode *shimast.Node) bool {
	switch typeNode.Kind {
	case shimast.KindExpressionWithTypeArguments:
		return analyzer.showsType(typeNode.Expression())
	case shimast.KindTypeQuery:
		symbol := resolveTypeSymbol(analyzer.checker, typeNode.AsTypeQueryNode().ExprName)

		return symbol == nil || symbol.ValueDeclaration() == nil || analyzer.declarationShows(symbol)
	default:
		return true
	}
}
