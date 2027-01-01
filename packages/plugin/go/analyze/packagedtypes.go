package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// packagedType is a type that a package declares, as an annotation names it, and the scope in which
// the annotation stands.
type packagedType struct {
	written, declaration *shimast.Node
	symbol               *shimast.Symbol
	scope                *typeScope
}

// packagedShape resolves a reference to a type that a package declares. Its structure is read at once
// where a type argument has a condition, and otherwise only where a function of it is called or
// compared.
func (analyzer *Analyzer) packagedShape(
	typeNode *shimast.Node, symbol *shimast.Symbol, declaration *shimast.Node,
) *shape {
	hasCondition := slices.ContainsFunc(typeNode.TypeArguments(), analyzer.asksForProof)
	if hasCondition && isNamedType(declaration) && !isClassLike(declaration) {
		// A member that is not read, such as one under a symbol, leaves the type as it was.
		structure := analyzer.usedShape(typeNode, symbol, declaration)
		if all(structure.fields, isReadMember) {
			return structure
		}
	}

	resolved := analyzer.outsideShape(typeNode)
	resolved.packaged = &packagedType{
		written: typeNode, declaration: declaration, symbol: symbol, scope: analyzer.scope,
	}
	// A type parameter stands for a type without a condition here.
	resolved.contractFree = resolved.contractFree ||
		resolved.unresolved && !hasCondition && analyzer.thisIn(typeNode) == nil

	return resolved
}

// asksForProof reports whether the type of an annotation has a condition or a function.
func (analyzer *Analyzer) asksForProof(typeNode *shimast.Node) bool {
	stands := analyzer.shapeOf(typeNode)

	return !analyzer.isContractFree(stands, map[*shape]bool{}) ||
		findPart(stands, isFunctionShape, map[*shape]bool{}) != nil
}

func isReadMember(member *field) bool { return member.shape.kind != shapeUnsupported }

// packagedClass is the type of the instances of a class that a package declares.
func (analyzer *Analyzer) packagedClass(class *shimast.Node) *shape {
	resolved := unresolvedShape()
	resolved.contractFree = !analyzer.declaresContract(class, map[*shimast.Node]bool{})
	resolved.packaged = &packagedType{
		written: nil, declaration: class, symbol: analyzer.symbolOfClass(class), scope: nil,
	}

	return resolved
}

// structureOf is a type with the structure that the package declares for it, or the type itself.
func (analyzer *Analyzer) structureOf(current *shape) *shape {
	if current == nil || current.packaged == nil || !isNamedType(current.packaged.declaration) {
		return current
	}

	if _, found := analyzer.packageStructures[current]; !found {
		// A type can refer to itself.
		analyzer.packageStructures[current] = current
		analyzer.packageStructures[current] = analyzer.whole(func() *shape {
			return analyzer.newStructure(current.packaged)
		})
	}

	return analyzer.packageStructures[current]
}

func (analyzer *Analyzer) newStructure(named *packagedType) *shape {
	var structure *shape

	analyzer.within(named.scope, func() {
		if len(named.declaration.TypeParameters()) == settings.EmptyLength {
			structure = analyzer.declaredShape(named.symbol, named.declaration)
		} else {
			structure = analyzer.usedShape(named.written, named.symbol, named.declaration)
		}

		if !isTypeAlias(named.declaration) || structure.kind != shapeAnything {
			return
		}

		// A union with a member that is not read is unknown as a whole.
		analyzer.within(analyzer.scopeOfUse(named.written, named.declaration), func() {
			structure = analyzer.structureBehind(named.declaration.Type())
		})
	})

	return structure
}

// structureBehind is the structure of the type that an alias names.
func (analyzer *Analyzer) structureBehind(body *shimast.Node) *shape {
	kind := shapeUnion

	switch body.Kind {
	case shimast.KindParenthesizedType:
		return analyzer.structureBehind(body.Type())
	case shimast.KindIntersectionType:
		kind = shapeIntersection
	case shimast.KindUnionType:
	default:
		return analyzer.structureOf(analyzer.shapeOf(body))
	}

	var members []*shape

	body.ForEachChild(func(part *shimast.Node) bool {
		members = append(members, analyzer.structureBehind(part))

		return false
	})

	return newShape(kind, nodeText(sourceFileOf(body), body), members...)
}

// isOnePackagedType reports whether two types are uses of one type of a package, both without a
// condition, so that they ask for the same.
func isOnePackagedType(first, second *shape) bool {
	return first.packaged != nil && second.packaged != nil && first.contractFree && second.contractFree &&
		first.packaged.declaration == second.packaged.declaration
}
