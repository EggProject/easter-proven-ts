package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// containsContract reports whether a value of a written type can carry a
// library contract: the annotation mentions one, or a type it names does,
// however far away that is declared.
func (analyzer *Analyzer) containsContract(node *shimast.Node) bool {
	return analyzer.reachesContract(node, map[*shimast.Node]bool{})
}

// reachesContract is containsContract, with the declarations already looked at.
func (analyzer *Analyzer) reachesContract(node *shimast.Node, seen map[*shimast.Node]bool) bool {
	// What a function in a declared type takes and returns is no part of a value.
	if node == nil || len(seen) > settings.EmptyLength && isFunctionSignature(node) {
		return false
	}

	if name := referencedName(node); name != nil && (analyzer.contractOf(node) != nil ||
		analyzer.namesContract(resolveTypeSymbol(analyzer.checker, name), seen)) {
		return true
	}

	return node.ForEachChild(func(child *shimast.Node) bool { return analyzer.reachesContract(child, seen) })
}

// namesContract reports whether what a name in a type stands for carries a
// library contract.
func (analyzer *Analyzer) namesContract(symbol *shimast.Symbol, seen map[*shimast.Node]bool) bool {
	if symbol == nil {
		return false
	}

	if analyzer.scope != nil {
		if stands, found := analyzer.scope.parameters[symbol]; found {
			return analyzer.mayHaveConditions(stands, map[*shape]bool{})
		}
	}

	return slices.ContainsFunc(symbol.Declarations(), func(declaration *shimast.Node) bool {
		return analyzer.declaresContract(declaration, seen)
	})
}

// declaresContract reports whether a declaration has a library contract in the
// type of its values. The answer is kept, so that each declaration is read
// once: when nothing was found from the first one on, nothing was found in any
// of those it led to either.
func (analyzer *Analyzer) declaresContract(declaration *shimast.Node, seen map[*shimast.Node]bool) bool {
	if known, found := analyzer.contractDeclarations[declaration]; found {
		return known
	}

	if seen[declaration] || isStandardLibraryFile(sourceFileOf(declaration)) {
		return false
	}

	isFirst := len(seen) == settings.EmptyLength
	seen[declaration] = true

	found := false

	// Its own type parameters stand for nothing here: the type arguments are
	// read where they are written.
	analyzer.within(nil, func() {
		found = slices.ContainsFunc(declaredTypes(declaration), func(part *shimast.Node) bool {
			return analyzer.reachesContract(part, seen)
		})
	})

	switch {
	case found:
		analyzer.contractDeclarations[declaration] = true
	case isFirst:
		for read := range seen {
			analyzer.contractDeclarations[read] = false
		}

		clear(seen)
	default:
	}

	return found
}

// declaredTypes are the written types of the values of a declaration. What the
// methods and the functions among them take and return is no part of a value.
func declaredTypes(declaration *shimast.Node) []*shimast.Node {
	switch declaration.Kind {
	case shimast.KindTypeAliasDeclaration, shimast.KindJSTypeAliasDeclaration:
		return []*shimast.Node{declaration.Type()}
	case shimast.KindTypeParameter:
		parameter := declaration.AsTypeParameterDeclaration()

		return []*shimast.Node{parameter.Constraint, parameter.DefaultType}
	case shimast.KindInterfaceDeclaration, shimast.KindClassDeclaration, shimast.KindClassExpression:
		return objectTypes(declaration)
	case shimast.KindFunctionDeclaration, shimast.KindMethodDeclaration, shimast.KindMethodSignature:
		// typeof names a function: its type is what it takes and returns.
		return signatureTypes(declaration)
	case shimast.KindVariableDeclaration, shimast.KindParameter, shimast.KindPropertySignature,
		shimast.KindPropertyDeclaration:
		if declaration.Type() == nil && declaration.Initializer() != nil &&
			shimast.IsFunctionLike(declaration.Initializer()) {
			return signatureTypes(declaration.Initializer())
		}

		return []*shimast.Node{declaration.Type()}
	default:
		return nil
	}
}

func signatureTypes(signature *shimast.Node) []*shimast.Node {
	parameters := signature.Parameters()
	types := make([]*shimast.Node, settings.EmptyLength, singleMember+len(parameters))
	types = append(types, signature.Type())

	for _, parameter := range parameters {
		types = append(types, parameter.Type())
	}

	return types
}

// objectTypes are the types an interface or class extends and those of its
// members.
func objectTypes(declaration *shimast.Node) []*shimast.Node {
	types := extendedBy(declaration)

	for _, member := range declaration.Members() {
		switch member.Kind {
		case shimast.KindPropertySignature, shimast.KindPropertyDeclaration, shimast.KindGetAccessor,
			shimast.KindIndexSignature:
			types = append(types, member.Type())
		case shimast.KindConstructor:
			types = append(types, signatureTypes(member)...)
		default:
		}
	}

	return types
}

// isFunctionSignature reports whether a written type is a function, or a member
// of an object type that is called.
func isFunctionSignature(node *shimast.Node) bool {
	return node.Kind == shimast.KindFunctionType || node.Kind == shimast.KindConstructorType ||
		node.Kind == shimast.KindMethodSignature || node.Kind == shimast.KindCallSignature ||
		node.Kind == shimast.KindConstructSignature
}

// mayHaveConditions is hasConditions while shapes are still being resolved: a
// shape that is not filled yet counts as one with conditions.
func (analyzer *Analyzer) mayHaveConditions(current *shape, seen map[*shape]bool) bool {
	if seen[current] {
		return false
	}

	seen[current] = true

	if analyzer.incomplete[current] {
		declaration := current.declaration

		return declaration == nil ||
			declaration.Kind != shimast.KindTypeParameter && len(declaration.TypeParameters()) > settings.EmptyLength ||
			analyzer.declaresContract(declaration, map[*shimast.Node]bool{})
	}

	return analyzer.hasOwnCondition(current) ||
		slices.ContainsFunc(current.members, func(member *shape) bool {
			return analyzer.mayHaveConditions(member, seen)
		}) ||
		slices.ContainsFunc(current.fields, func(declared *field) bool {
			return analyzer.mayHaveConditions(declared.shape, seen)
		})
}

// hasOwnCondition reports whether a shape has a condition outside of its
// members and fields.
func (analyzer *Analyzer) hasOwnCondition(current *shape) bool {
	switch current.kind {
	case shapeUnsupported:
		return true
	case shapeScalar:
		return current.contract.Predicate != nil
	case shapeFunction:
		return analyzer.signatureHasContract(current)
	default:
		return false
	}
}

// signatureHasContract reports whether what a function takes or returns has a
// contract: ReturnType and Parameters take it from there.
func (analyzer *Analyzer) signatureHasContract(function *shape) bool {
	if function.signature == nil {
		return false
	}

	found := false

	analyzer.within(function.scope, func() {
		found = slices.ContainsFunc(signatureTypes(function.signature), analyzer.containsContract)
	})

	return found
}
