package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// The checker knows no condition, and a condition decides no relation between two types.
// So it is asked which branch of a conditional type TypeScript takes: the rules of its
// relation are not written a second time here. It is asked with the types that the type
// parameters stand for at the use, which a scope keeps beside their shapes.

// typeStandIns are the type parameters in an annotation, and what each stands for. One that is
// not known makes the whole unknown.
type typeStandIns struct {
	sources, targets []*shimchecker.Type
	isUnknown        bool
}

func (analyzer *Analyzer) addStandIn(standIns *typeStandIns, symbol *shimast.Symbol, target *shimchecker.Type) {
	standIns.isUnknown = standIns.isUnknown || target == nil
	standIns.sources = append(standIns.sources, analyzer.checker.GetDeclaredTypeOfSymbol(symbol))
	standIns.targets = append(standIns.targets, target)
}

// standInsOf are the type parameters in an annotation that are not declared inside of it, and
// its places to infer, which stand for any.
func (analyzer *Analyzer) standInsOf(typeNode *shimast.Node) typeStandIns {
	var (
		standIns typeStandIns
		visit    func(node *shimast.Node) bool
	)

	visit = func(node *shimast.Node) bool {
		if node.Kind == shimast.KindInferType {
			symbol := node.AsInferTypeNode().TypeParameter.Symbol()
			analyzer.addStandIn(&standIns, symbol, analyzer.checker.GetAnyType())
		} else if symbol := analyzer.outerParameter(node, typeNode); symbol != nil {
			analyzer.addStandIn(&standIns, symbol, analyzer.scope.checkerType(symbol))
		}

		return standIns.isUnknown || node.ForEachChild(visit)
	}
	visit(typeNode)

	return standIns
}

// checkerTypeOf is the type of the checker for an annotation in the current scope, with
// every place to infer as any. It is nil when a type parameter in it stands for a type that
// is not known.
func (analyzer *Analyzer) checkerTypeOf(typeNode *shimast.Node) *shimchecker.Type {
	if analyzer.thisIn(typeNode) != nil {
		return nil
	}

	standIns := analyzer.standInsOf(typeNode)
	if standIns.isUnknown {
		return nil
	}

	declared := analyzer.checker.GetTypeAtLocation(typeNode)
	if declared == nil || len(standIns.sources) == settings.EmptyLength {
		return declared
	}

	return shimchecker.Checker_instantiateType(
		analyzer.checker, declared, shimchecker.Checker_newTypeMapper(standIns.sources, standIns.targets))
}

// outerParameter is the type parameter that a node names, unless it is declared inside of
// typeNode, or nil.
func (analyzer *Analyzer) outerParameter(node, typeNode *shimast.Node) *shimast.Symbol {
	name := referencedName(node)
	if name == nil {
		return nil
	}

	symbol := resolveTypeSymbol(analyzer.checker, name)
	if symbol == nil || symbol.Flags()&shimast.SymbolFlagsTypeParameter == noFlags ||
		len(symbol.Declarations()) == settings.EmptyLength ||
		isInside(symbol.Declarations()[settings.FirstElement], typeNode) {
		return nil
	}

	return symbol
}

// checkerType is the type of the checker that a type parameter stands for, or nil.
func (scope *typeScope) checkerType(parameter *shimast.Symbol) *shimchecker.Type {
	if scope == nil || scope.open[parameter] {
		return nil
	}

	return scope.declared[parameter]
}

// innerOf is inner with the type of the checker that the type parameter stands for, or nil.
func (scope *typeScope) innerOf(
	parameter *shimast.Symbol, stands *shape, declared *shimchecker.Type,
) *typeScope {
	next := scope.inner(parameter, stands)
	if declared != nil {
		next.declared[parameter] = declared
	}

	return next
}

// checkerMember is the part of a union of the checker that a member of the shape of the
// same type is, or nil when several look like it.
func (analyzer *Analyzer) checkerMember(member *shape, declared *shimchecker.Type) *shimchecker.Type {
	switch {
	case declared == nil:
		return nil
	case !analyzer.incomplete[member] && !isUncheckedShape(member):
		return analyzer.onlyAgreeing(member, typeParts(declared))
	case isUnion(declared):
		return nil
	default:
		return declared
	}
}

// onlyAgreeing is the one type of the checker that looks like a shape, or nil.
func (analyzer *Analyzer) onlyAgreeing(member *shape, parts []*shimchecker.Type) *shimchecker.Type {
	agreeing := slices.DeleteFunc(slices.Clone(parts), func(part *shimchecker.Type) bool {
		return !analyzer.partAgrees(member, part)
	})

	if len(agreeing) != singleMember {
		return nil
	}

	return agreeing[settings.FirstElement]
}

func isUnion(declared *shimchecker.Type) bool {
	return declared.Flags()&(shimchecker.TypeFlagsUnion|shimchecker.TypeFlagsNever) != noFlags
}

// checkerRelation is the relation of a type with the one that stands after extends, as the
// checker knows it. With a place to infer it can only tell that a type does not relate.
func (analyzer *Analyzer) checkerRelation(source *shimchecker.Type, target *shimast.Node) relation {
	if source == nil || source.Flags()&(shimchecker.TypeFlagsAny|shimchecker.TypeFlagsInstantiable) != noFlags {
		return undecidedRelation
	}

	switch declared := analyzer.checkerTypeOf(target); {
	case declared == nil:
		return undecidedRelation
	case !analyzer.checker.IsTypeAssignableTo(source, declared):
		return notRelated
	case hasInferredPlace(target):
		return undecidedRelation
	default:
		return related
	}
}
