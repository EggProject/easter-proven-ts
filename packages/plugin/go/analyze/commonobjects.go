package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// The type of a method can hide the fields that its function asks for: TypeScript compares
// the parameters of methods in both directions, so a method with a parameter of type First
// can stand for a function with a parameter of type Second, although First does not have
// the fields of Second. It gets there through a type that has the fields of both, or behind
// an assertion, and an object with all of them has to exist.

// haveCommonObject reports whether two object types, each with a field that the other one
// does not show, can be the types of one object: a type of the project has the fields of
// both.
func (analyzer *Analyzer) haveCommonObject(first, second *shape) bool {
	if !isPlainObject(first) || !isPlainObject(second) || fits(first, second) || fits(second, first) {
		return false
	}

	asked := shapePair{target: first, source: second}

	known, found := analyzer.commonObjects[asked]
	if !found {
		known = slices.ContainsFunc(analyzer.fieldsMade(), func(names map[string]bool) bool {
			return hasRequiredNames(names, first) && hasRequiredNames(names, second)
		})
		analyzer.commonObjects[asked] = known
	}

	return known
}

func hasRequiredNames(names map[string]bool, asked *shape) bool {
	return all(asked.fields, func(current *field) bool { return current.optional || names[current.name] })
}

// fieldsMade are the names of the fields of each object type that the project writes or names,
// of each object that a literal or a call gives, and of each type that comes from outside.
func (analyzer *Analyzer) fieldsMade() []map[string]bool {
	if analyzer.madeFields != nil {
		return analyzer.madeFields
	}

	analyzer.madeFields = []map[string]bool{}
	seen := map[*shimchecker.Type]bool{}

	for _, file := range slices.DeleteFunc(slices.Clone(analyzer.program.SourceFiles()), analyzer.isOutside) {
		visitAll(file.AsNode(), func(node *shimast.Node) {
			for _, made := range analyzer.typesMade(node) {
				analyzer.addFieldsMade(made, seen)
			}
		})
	}

	for brought := range analyzer.memberIndex().searched {
		analyzer.addFieldsMade(brought, seen)
	}

	return analyzer.madeFields
}

// typesMade are the types of the objects that a node writes or gives.
func (analyzer *Analyzer) typesMade(node *shimast.Node) []*shimchecker.Type {
	switch node.Kind {
	case shimast.KindInterfaceDeclaration, shimast.KindClassDeclaration, shimast.KindClassExpression,
		shimast.KindTypeLiteral, shimast.KindIntersectionType:
		return analyzer.objectTypes(node)
	case shimast.KindObjectLiteralExpression, shimast.KindCallExpression, shimast.KindNewExpression,
		shimast.KindAwaitExpression, shimast.KindTypeReference:
		made := analyzer.checker.GetTypeAtLocation(node)
		if made != nil && made.Flags()&shimchecker.TypeFlagsUnion != noFlags {
			return made.Types()
		}

		if made != nil {
			// An object of an intersection has the fields of all its members.
			return []*shimchecker.Type{made}
		}
	default:
	}

	return nil
}

func (analyzer *Analyzer) addFieldsMade(made *shimchecker.Type, seen map[*shimchecker.Type]bool) {
	if seen[made] {
		return
	}

	seen[made] = true

	if !analyzer.isReferenceType(made) || made.Symbol() != nil && made.Symbol().ValueDeclaration() != nil &&
		isStandardLibraryFile(sourceFileOf(made.Symbol().ValueDeclaration())) {
		return
	}

	names := map[string]bool{}
	for _, member := range shimchecker.Checker_getPropertiesOfType(analyzer.checker, made) {
		names[member.Name()] = true
	}

	if len(names) > settings.EmptyLength {
		analyzer.madeFields = append(analyzer.madeFields, names)
	}
}
