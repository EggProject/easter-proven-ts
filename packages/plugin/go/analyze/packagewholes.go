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
		if !isHarmlessUseOfFunction(use, names) {
			return use
		}
	}

	return analyzer.changeOfMembers(names)
}

// usesOfFunction are the uses of the name of a function, behind its declaration. value is
// the function itself, or its name.
func (analyzer *Analyzer) usesOfFunction(value *shimast.Node) []*shimast.Node {
	name := value.Name()

	if value.Kind == shimast.KindIdentifier {
		declaration := onlyDeclarationIn(sourceFileOf(value), analyzer.checker.GetSymbolAtLocation(value))
		if declaration == nil {
			return nil
		}

		name = declaration.Name()
	}

	if name == nil || name.Kind != shimast.KindIdentifier {
		return nil
	}

	symbol := analyzer.checker.GetSymbolAtLocation(name)

	return slices.DeleteFunc(slices.Clone(analyzer.identifiersOf(sourceFileOf(value))[name.Text()]),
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
			change := changeOfMember(analyzer.identifiersOf(file)[name])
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
			return parent.Name() == name && !isAssignedTarget(parent) &&
				!isHarmlessUseOfFunction(parent, map[string]bool{})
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
// it, asks what it is, or gives it to a member of the exports, whose name it adds.
func isHarmlessUseOfFunction(use *shimast.Node, names map[string]bool) bool {
	placed := outerParent(use)

	switch parent := placed.parent; parent.Kind {
	case shimast.KindPropertyAccessExpression:
		return true
	case shimast.KindCallExpression, shimast.KindNewExpression:
		return parent.Expression() == placed.child
	case shimast.KindBinaryExpression:
		return isQuestionAboutType(use) || isGivenToExports(parent.AsBinaryExpression(), placed.child, names)
	default:
		return isQuestionAboutType(use)
	}
}

// isGivenToExports reports whether an assignment gives a value to module.exports, to
// exports, or to a member, whose name it adds, and hands it on to nothing else.
func isGivenToExports(assignment *shimast.BinaryExpression, value *shimast.Node, names map[string]bool) bool {
	if assignment.Right != value || assignment.OperatorToken.Kind != shimast.KindEqualsToken {
		return false
	}

	switch target := skipOuter(assignment.Left); {
	case isExportsObject(target):
	case target.Kind == shimast.KindPropertyAccessExpression:
		names[target.Name().Text()] = true
	default:
		return false
	}

	return losesValue(assignment.AsNode(), names)
}

// losesValue reports whether the value of an assignment of a function goes nowhere else
// than to another name of the exports.
func losesValue(assignment *shimast.Node, names map[string]bool) bool {
	placed := outerParent(assignment)

	switch placed.parent.Kind {
	case shimast.KindExpressionStatement:
		return true
	case shimast.KindBinaryExpression:
		around := placed.parent.AsBinaryExpression()
		if around.OperatorToken.Kind == shimast.KindCommaToken {
			return around.Left == placed.child || losesValue(placed.parent, names)
		}

		return isGivenToExports(around, placed.child, names)
	default:
		return false
	}
}
