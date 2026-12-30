package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// isPlainDataValue reports whether an exported value is declared as plain
// data: a constant or variable whose type is made of strings, numbers,
// booleans, null, undefined, literals, and objects and arrays of these. No
// code belongs to such a value, and the prover knows nothing about it but its
// type. A condition type of the library is no plain data: the prover would
// believe the condition. Neither is a type TypeScript does not find.
func (analyzer *Analyzer) isPlainDataValue(value *shimast.Symbol) bool {
	return analyzer.holdsPlainData(value, map[*shimast.Node]bool{})
}

// holdsPlainData reports whether each declaration of a value gives it plain
// data, by its type or, without one, by its expression.
func (analyzer *Analyzer) holdsPlainData(value *shimast.Symbol, seen map[*shimast.Node]bool) bool {
	return value != nil && len(value.Declarations()) > settings.EmptyLength &&
		everyNode(value.Declarations(), func(declaration *shimast.Node) bool {
			switch {
			case seen[declaration]:
				return true
			case declaration.Kind == shimast.KindExportAssignment:
				return analyzer.isPlainExpression(declaration.Expression(), seen)
			case declaration.Kind != shimast.KindVariableDeclaration:
				return false
			case declaration.Type() != nil:
				return analyzer.isPlainData(declaration.Type(), seen)
			default:
				seen[declaration] = true

				return declaration.Initializer() != nil && analyzer.isPlainExpression(declaration.Initializer(), seen)
			}
		})
}

// isPlainExpression reports whether an expression in a declaration file is
// plain data: a literal, the name of a value of plain data, an object of
// these, or a value with a type of plain data behind "as". Tools that write
// the types of a stylesheet use these forms.
func (analyzer *Analyzer) isPlainExpression(expression *shimast.Node, seen map[*shimast.Node]bool) bool {
	switch expression.Kind {
	case shimast.KindStringLiteral, shimast.KindNumericLiteral, shimast.KindTrueKeyword, shimast.KindFalseKeyword:
		return true
	case shimast.KindPrefixUnaryExpression:
		return expression.AsPrefixUnaryExpression().Operand.Kind == shimast.KindNumericLiteral
	case shimast.KindAsExpression:
		if shimast.IsConstAssertion(expression) {
			return analyzer.isPlainExpression(expression.Expression(), seen)
		}

		return analyzer.isPlainData(expression.Type(), seen)
	case shimast.KindIdentifier:
		return analyzer.holdsPlainData(analyzer.withoutAlias(analyzer.checker.GetSymbolAtLocation(expression)), seen)
	case shimast.KindObjectLiteralExpression:
		return everyNode(expression.Properties(), func(property *shimast.Node) bool {
			return analyzer.isPlainProperty(property, seen)
		})
	default:
		return false
	}
}

// isPlainProperty reports whether a property of an object literal, written
// with its value or as the name of a variable, is plain data.
func (analyzer *Analyzer) isPlainProperty(property *shimast.Node, seen map[*shimast.Node]bool) bool {
	switch property.Kind {
	case shimast.KindPropertyAssignment:
		return analyzer.isPlainExpression(property.Initializer(), seen)
	case shimast.KindShorthandPropertyAssignment:
		named := analyzer.checker.GetShorthandAssignmentValueSymbol(property)

		return analyzer.holdsPlainData(analyzer.withoutAlias(named), seen)
	default:
		return false
	}
}

// everyNode reports whether a condition holds for each node.
func everyNode(nodes []*shimast.Node, holds func(node *shimast.Node) bool) bool {
	return !slices.ContainsFunc(nodes, func(node *shimast.Node) bool { return !holds(node) })
}

// isPlainData reports whether a type annotation allows only plain data. Every
// kind of type that is not listed is something else. The declarations in seen
// are being examined further up: a type that refers to itself.
func (analyzer *Analyzer) isPlainData(typeNode *shimast.Node, seen map[*shimast.Node]bool) bool {
	switch typeNode.Kind {
	case shimast.KindStringKeyword, shimast.KindNumberKeyword, shimast.KindBooleanKeyword,
		shimast.KindUndefinedKeyword, shimast.KindLiteralType:
		return true
	case shimast.KindTypeLiteral:
		return analyzer.hasPlainMembers(typeNode.Members(), seen)
	case shimast.KindTypeReference:
		return analyzer.namesPlainData(typeNode.AsTypeReferenceNode().TypeName, typeNode.TypeArguments(), seen)
	default:
		parts, composed := composedTypes(typeNode)

		return composed && everyNode(parts, func(part *shimast.Node) bool { return analyzer.isPlainData(part, seen) })
	}
}

// composedTypes returns the types that an array, a tuple, a union, an
// intersection, readonly or parentheses put together, or false for any other type.
func composedTypes(typeNode *shimast.Node) ([]*shimast.Node, bool) {
	switch typeNode.Kind {
	case shimast.KindArrayType:
		return []*shimast.Node{typeNode.AsArrayTypeNode().ElementType}, true
	case shimast.KindTupleType:
		return typeNode.Elements(), true
	case shimast.KindUnionType:
		return typeNode.AsUnionTypeNode().Types.Nodes, true
	case shimast.KindIntersectionType:
		return typeNode.AsIntersectionTypeNode().Types.Nodes, true
	case shimast.KindTypeOperator:
		return []*shimast.Node{typeNode.Type()}, typeNode.AsTypeOperatorNode().Operator == shimast.KindReadonlyKeyword
	case shimast.KindParenthesizedType, shimast.KindNamedTupleMember, shimast.KindOptionalType, shimast.KindRestType:
		return []*shimast.Node{typeNode.Type()}, true
	default:
		return nil, false
	}
}

// hasPlainMembers reports whether an object type has only properties and
// index signatures of plain data.
func (analyzer *Analyzer) hasPlainMembers(members []*shimast.Node, seen map[*shimast.Node]bool) bool {
	return everyNode(members, func(member *shimast.Node) bool {
		return (member.Kind == shimast.KindPropertySignature || member.Kind == shimast.KindIndexSignature) &&
			member.Type() != nil && analyzer.isPlainData(member.Type(), seen)
	})
}

// namesPlainData reports whether a name with its type arguments is a type
// alias or an interface of plain data, or one of the types of the standard
// library that are arrays and objects of their arguments.
func (analyzer *Analyzer) namesPlainData(
	name *shimast.Node,
	typeArguments []*shimast.Node,
	seen map[*shimast.Node]bool,
) bool {
	symbol := resolveTypeSymbol(analyzer.checker, name)
	if symbol == nil || len(symbol.Declarations()) == settings.EmptyLength {
		return false
	}

	if isStandardLibraryFile(sourceFileOf(symbol.Declarations()[settings.FirstElement])) {
		return slices.Contains(
			[]string{arrayTypeName, readonlyArrayTypeName, "Record", "Readonly"},
			symbol.Name(),
		) && everyNode(typeArguments, func(argument *shimast.Node) bool { return analyzer.isPlainData(argument, seen) })
	}

	return everyNode(symbol.Declarations(), func(declaration *shimast.Node) bool {
		return analyzer.declaresPlainData(declaration, seen)
	})
}

// declaresPlainData reports whether a type alias or an interface, with what
// it extends, is plain data. A type of the library, a type parameter, a class
// and an enum are not. The file decides for a type of the library, not what its
// declaration leads to: in an excluded package nobody checks that the file with
// Contract beside it is the one of the library, and another one can make a
// condition type a plain number.
func (analyzer *Analyzer) declaresPlainData(declaration *shimast.Node, seen map[*shimast.Node]bool) bool {
	if seen[declaration] {
		return true
	}

	seen[declaration] = true

	if analyzer.isLibraryFile(sourceFileOf(declaration)) {
		return false
	}

	switch declaration.Kind {
	case shimast.KindTypeAliasDeclaration:
		return analyzer.isPlainData(declaration.Type(), seen)
	case shimast.KindInterfaceDeclaration:
		return analyzer.hasPlainMembers(declaration.Members(), seen) &&
			everyNode(extendedByInterface(declaration), func(base *shimast.Node) bool {
				return analyzer.namesPlainData(referencedName(base), base.TypeArguments(), seen)
			})
	default:
		return false
	}
}

// extendedByInterface returns the types an interface extends.
func extendedByInterface(declaration *shimast.Node) []*shimast.Node {
	clauses := declaration.AsInterfaceDeclaration().HeritageClauses
	if clauses == nil {
		return nil
	}

	return extendedTypes(clauses.Nodes)
}
