package analyze

import (
	"maps"
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
)

// A function that is module.exports is the object with the other exports too, as in
// module.exports = api; module.exports.priceOf = priceOf. Every name of the function is
// then another name of the exports. This file looks for a use of one that can change them.

// changeOfFunction is a use of a function that is the exports of a file which can change
// its members, or nil.
func (analyzer *Analyzer) changeOfFunction(value *shimast.Node) *shimast.Node {
	names := map[string]bool{}

	for _, use := range analyzer.usesOfFunction(value) {
		if !isHarmlessUseOfFunction(use) && !isGivenToExports(use, names) {
			return use
		}
	}

	return analyzer.changeOfMembers(names)
}

// usesOfFunction are the uses of the names of a function, behind their declarations. value
// is the function itself, or its name. In const price = function own() {} it has two.
func (analyzer *Analyzer) usesOfFunction(value *shimast.Node) []*shimast.Node {
	uses := analyzer.usesOfName(value.Name())

	if value.Kind == shimast.KindIdentifier {
		declaration := onlyDeclarationIn(sourceFileOf(value), analyzer.checker.GetSymbolAtLocation(value))
		if declaration == nil {
			return nil
		}

		uses = analyzer.usesOfName(declaration.Name())
		if declaration.Kind == shimast.KindVariableDeclaration && declaration.Initializer() != nil {
			uses = append(uses, analyzer.usesOfName(skipOuter(declaration.Initializer()).Name())...)
		}
	}

	return uses
}

// usesOfName are the uses of a name behind its declaration.
func (analyzer *Analyzer) usesOfName(name *shimast.Node) []*shimast.Node {
	if name == nil || name.Kind != shimast.KindIdentifier {
		return nil
	}

	symbol := analyzer.checker.GetSymbolAtLocation(name)

	return slices.DeleteFunc(slices.Clone(analyzer.usesIn(sourceFileOf(name)).written[name.Text()]),
		func(use *shimast.Node) bool {
			return use == name || isNameOfMember(use) || analyzer.checker.GetSymbolAtLocation(use) != symbol &&
				use.Parent.Kind != shimast.KindShorthandPropertyAssignment
		})
}

// changeOfMembers is a use of a member with one of some names, in any file, that can
// change the function that it holds, or nil.
func (analyzer *Analyzer) changeOfMembers(names map[string]bool) *shimast.Node {
	for _, name := range slices.Sorted(maps.Keys(names)) {
		for _, file := range analyzer.program.SourceFiles() {
			change := changeOfMember(analyzer.usesIn(file).written[name])
			if change != nil && !isStandardLibraryFile(file) {
				return change
			}
		}
	}

	return nil
}

// changeOfMember is the first of the members with some names, or of the names that a
// pattern takes, whose use can change the function that it holds, or nil.
func changeOfMember(names []*shimast.Node) *shimast.Node {
	found := slices.IndexFunc(names, func(name *shimast.Node) bool {
		switch parent := name.Parent; parent.Kind {
		case shimast.KindPropertyAccessExpression:
			return parent.Name() == name && !isAssignedTarget(parent) && !isHarmlessUseOfFunction(parent)
		case shimast.KindBindingElement:
			return true
		default:
			return false
		}
	})
	if found == notFound {
		return nil
	}

	return names[found]
}

// isHarmlessUseOfFunction reports whether a use of a function calls it, names a member of
// it, or asks what it is.
func isHarmlessUseOfFunction(use *shimast.Node) bool {
	placed := uncastPlace(use)

	switch parent := placed.parent; parent.Kind {
	case shimast.KindPropertyAccessExpression:
		return true
	case shimast.KindCallExpression, shimast.KindNewExpression:
		return parent.Expression() == placed.child
	default:
		return isQuestionAboutType(use)
	}
}

// isGivenToExports reports whether a statement such as module.exports = api, or
// api.default = api, gives the function with a name to the exports, or to a member of them,
// whose name it adds, and to nothing else.
func isGivenToExports(use *shimast.Node, names map[string]bool) bool {
	placed := uncastPlace(use)

	for placed.parent.Kind == shimast.KindBinaryExpression {
		assignment := placed.parent.AsBinaryExpression()
		if assignment.Right != placed.child || assignment.OperatorToken.Kind != shimast.KindEqualsToken {
			return false
		}

		switch {
		case isExportsObject(assignment.Left):
		case isMemberOfExports(assignment.Left, use.Text()):
			names[assignment.Left.Name().Text()] = true
		default:
			return false
		}

		placed = uncastPlace(placed.parent)
	}

	return placed.parent.Kind == shimast.KindExpressionStatement
}

// isMemberOfExports reports whether an expression names a member of the exports, or of the
// function with a name that is the exports.
func isMemberOfExports(member *shimast.Node, function string) bool {
	return member.Kind == shimast.KindPropertyAccessExpression &&
		(isExportsObject(member.Expression()) || isNamed(member.Expression(), function))
}

// losesValue reports whether the value of an assignment to the exports goes nowhere else
// than to another name of them, as in exports = module.exports = value.
func losesValue(assignment *shimast.Node) bool {
	placed := uncastPlace(assignment)

	if placed.parent.Kind != shimast.KindBinaryExpression {
		return placed.parent.Kind == shimast.KindExpressionStatement
	}

	around := placed.parent.AsBinaryExpression()

	switch around.OperatorToken.Kind {
	case shimast.KindCommaToken:
		return around.Left == placed.child || losesValue(placed.parent)
	case shimast.KindEqualsToken:
		return around.Right == placed.child && isExportsObject(around.Left) && losesValue(placed.parent)
	case shimast.KindAmpersandAmpersandToken, shimast.KindBarBarToken:
		return losesValue(placed.parent)
	default:
		return false
	}
}
