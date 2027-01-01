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
	if node == nil {
		return false
	}

	// What a function in a declared type takes and returns is no part of a value. The result of a
	// call can be made of what the functions among its arguments return, as with map.
	if len(seen) > settings.EmptyLength && isAnyFunction(node) {
		return feedsCall(node) && analyzer.reachesContract(node.Type(), seen)
	}

	if class := analyzer.classOfThisType(node); class != nil {
		return analyzer.thisHasContract(class, seen)
	}

	if isExpressionName(node) {
		return analyzer.givesContract(node, seen)
	}

	return analyzer.referencesContract(node, seen) ||
		node.ForEachChild(func(child *shimast.Node) bool { return analyzer.reachesContract(child, seen) })
}

func isAnyFunction(node *shimast.Node) bool {
	return isFunctionSignature(node) || isFunctionExpression(node)
}

// feedsCall reports whether a function is written where a call can use it: it is called there, or
// is an argument or a part of one.
func feedsCall(function *shimast.Node) bool {
	around := function.Parent
	for around != nil {
		switch around.Kind {
		case shimast.KindCallExpression, shimast.KindNewExpression:
			return true
		case shimast.KindParenthesizedExpression, shimast.KindAsExpression, shimast.KindSatisfiesExpression,
			shimast.KindTypeAssertionExpression, shimast.KindNonNullExpression, shimast.KindBinaryExpression,
			shimast.KindPropertyAccessExpression, shimast.KindElementAccessExpression,
			shimast.KindConditionalExpression, shimast.KindPropertyAssignment,
			shimast.KindObjectLiteralExpression, shimast.KindArrayLiteralExpression, shimast.KindSpreadElement:
			around = around.Parent
		default:
			return false
		}
	}

	return false
}

// referencesContract reports whether a written type is a library contract, or
// names a declaration that carries one.
func (analyzer *Analyzer) referencesContract(typeNode *shimast.Node, seen map[*shimast.Node]bool) bool {
	name := referencedName(typeNode)

	return name != nil && (analyzer.contractOf(typeNode) != nil ||
		analyzer.namesContract(resolveTypeSymbol(analyzer.checker, name), seen))
}

// namesContract reports whether what a name in a type stands for carries a
// library contract.
func (analyzer *Analyzer) namesContract(symbol *shimast.Symbol, seen map[*shimast.Node]bool) bool {
	if symbol == nil {
		return false
	}

	if analyzer.scope != nil {
		if stands, found := analyzer.scope.parameters[symbol]; found {
			return analyzer.mayHaveConditions(stands)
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
	case shimast.KindTypeAliasDeclaration, shimast.KindJSTypeAliasDeclaration, shimast.KindGetAccessor:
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
		shimast.KindPropertyDeclaration, shimast.KindBindingElement, shimast.KindPropertyAssignment,
		shimast.KindShorthandPropertyAssignment, shimast.KindBinaryExpression, shimast.KindExportAssignment:
		if function := functionIn(declaration); function != nil {
			return signatureTypes(function)
		}

		return valueOrigins(declaration)
	default:
		return nil
	}
}

// functionIn is the function that a variable or a field without a written type
// is made of, or nil.
func functionIn(declaration *shimast.Node) *shimast.Node {
	initial := declaredValue(declaration)
	if declaration.Type() != nil || initial == nil || !isFunctionExpression(initial) {
		return nil
	}

	return initial
}

// declaredValue is the expression that a declaration gives its value, or nil.
func declaredValue(declaration *shimast.Node) *shimast.Node {
	switch declaration.Kind {
	case shimast.KindShorthandPropertyAssignment:
		// { price } has no initial value that could be a function: its name leads to the value.
		return nil
	case shimast.KindBinaryExpression:
		// make.price = price declares a field of the function make.
		return declaration.AsBinaryExpression().Right
	case shimast.KindExportAssignment:
		return declaration.Expression()
	default:
		return declaration.Initializer()
	}
}

// valueOrigins are what tells the type of a value: its written type, or else
// the expressions that it is made of, whose names say where a contract comes
// from. The checker has lost it, because the type of a primitive has no alias.
func valueOrigins(declaration *shimast.Node) []*shimast.Node {
	switch declaration.Kind {
	case shimast.KindPropertyAssignment:
		return []*shimast.Node{declaration.Initializer()}
	case shimast.KindShorthandPropertyAssignment:
		return []*shimast.Node{declaration.Name()}
	case shimast.KindBindingElement:
		return append(valueOrigins(declaration.Parent.Parent), declaration.Initializer())
	default:
	}

	if declaration.Type() != nil {
		return []*shimast.Node{declaration.Type()}
	}

	// The variable of a loop over a list has the type of an element.
	if list := declaration.Parent; list != nil && list.Kind == shimast.KindVariableDeclarationList &&
		list.Parent.Kind == shimast.KindForOfStatement {
		return []*shimast.Node{list.Parent.Expression()}
	}

	return []*shimast.Node{declaredValue(declaration)}
}

// isExpressionName reports whether a node is a name that is read as a value.
func isExpressionName(node *shimast.Node) bool {
	return node.Kind == shimast.KindIdentifier && shimast.IsExpressionNode(node) ||
		node.Kind == shimast.KindIdentifier && isMemberAccess(node.Parent) && node.Parent.Name() == node ||
		node.Kind == shimast.KindIdentifier && node.Parent.Kind == shimast.KindShorthandPropertyAssignment
}

// givesContract reports whether what a name in an expression gives carries a
// library contract. A function that is called gives only what it returns.
func (analyzer *Analyzer) givesContract(name *shimast.Node, seen map[*shimast.Node]bool) bool {
	symbol := resolveTypeSymbol(analyzer.checker, name)
	if name.Parent.Kind == shimast.KindShorthandPropertyAssignment {
		symbol = analyzer.withoutAlias(analyzer.checker.GetShorthandAssignmentValueSymbol(name.Parent))
	}

	function := calledFunction(name, symbol)
	if function == nil {
		return analyzer.namesContract(symbol, seen)
	}

	return analyzer.reachesContract(function.Type(), seen)
}

// calledFunction is the function that a name in an expression calls, or nil.
func calledFunction(name *shimast.Node, symbol *shimast.Symbol) *shimast.Node {
	callee := name
	if isMemberAccess(name.Parent) && name.Parent.Name() == name {
		callee = name.Parent
	}

	if symbol == nil || callee.Parent.Kind != shimast.KindCallExpression || callee.Parent.Expression() != callee ||
		len(symbol.Declarations()) != singleMember {
		return nil
	}

	declaration := symbol.Declarations()[settings.FirstElement]
	if shimast.IsFunctionLike(declaration) {
		return declaration
	}

	return functionIn(declaration)
}

func signatureTypes(signature *shimast.Node) []*shimast.Node {
	// A class takes what its constructor does, and gives an instance.
	if isClassLike(signature) {
		return objectTypes(signature)
	}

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
	types := heritageOf(declaration)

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

	for _, assigned := range assignedMembers(declaration) {
		types = append(types, writtenOfAssigned(assigned))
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

// isContractFree reports whether nothing in a type has a condition, also not in
// a part whose shape the plugin does not know. Such a type has to be written:
// what an expression gives can have a condition that the checker has dropped.
func (analyzer *Analyzer) isContractFree(current *shape, seen map[*shape]bool) bool {
	return !analyzer.remembered(analyzer.withCondition, current, seen, func() bool {
		switch {
		case current.unresolved:
			return !current.contractFree
		case analyzer.incomplete[current] || analyzer.hasOwnCondition(current) ||
			current.open && !analyzer.hidesNoContract(current, seen):
			return true
		default:
			return slices.ContainsFunc(shapesIn(current), func(part *shape) bool {
				return !analyzer.isContractFree(part, seen)
			})
		}
	})
}

// remembered answers whether a type or a part of it has something. It remembers the answers, because
// a chain of types would be walked once for each type of the chain. The types in seen are being
// looked at: inside of a circle they count as without it, and only the whole circle has an answer.
func (analyzer *Analyzer) remembered(
	known map[*shape]bool, current *shape, seen map[*shape]bool, has func() bool,
) bool {
	if answer, found := known[current]; found || seen[current] {
		return answer
	}

	isOutermost := len(seen) == settings.EmptyLength
	seen[current] = true
	answer := has()

	switch {
	case len(analyzer.incomplete) > settings.EmptyLength:
	case answer:
		known[current] = true
	case isOutermost:
		for part := range seen {
			known[part] = false
		}
	default:
	}

	return answer
}

// hidesNoContract reports whether the members that a shape leaves out have no condition:
// neither the declaration nor a type argument has one.
func (analyzer *Analyzer) hidesNoContract(current *shape, seen map[*shape]bool) bool {
	if current.declaration == nil || analyzer.declaresContract(current.declaration, map[*shimast.Node]bool{}) {
		return false
	}

	parameters := current.declaration.TypeParameters()

	return len(parameters) == settings.EmptyLength || current.use != nil &&
		all(parameters, func(parameter *shimast.Node) bool {
			argument, found := current.use.parameters[parameter.Symbol()]

			return found && analyzer.isContractFree(argument, seen)
		})
}

// shapesIn are the members and the types of the fields of a shape.
func shapesIn(current *shape) []*shape {
	parts := slices.Clone(current.members)
	for _, member := range current.fields {
		parts = append(parts, member.shape)
	}

	return parts
}

// mayHaveConditions is hasConditions while shapes are still being resolved: a
// shape that is not filled yet counts as one with conditions. What was looked at is kept for
// the whole question, also in the types that a function in it names: this and a type argument
// lead back to the type itself.
func (analyzer *Analyzer) mayHaveConditions(current *shape) bool {
	if analyzer.searched == nil {
		analyzer.searched = map[*shape]bool{}

		defer func() { analyzer.searched = nil }()
	}

	if analyzer.searched[current] {
		return false
	}

	analyzer.searched[current] = true

	if analyzer.incomplete[current] {
		declaration := current.declaration

		return declaration == nil ||
			declaration.Kind != shimast.KindTypeParameter && len(declaration.TypeParameters()) > settings.EmptyLength ||
			analyzer.declaresContract(declaration, map[*shimast.Node]bool{})
	}

	return analyzer.hasOwnCondition(current) ||
		slices.ContainsFunc(current.members, analyzer.mayHaveConditions) ||
		slices.ContainsFunc(current.fields, func(declared *field) bool {
			return analyzer.mayHaveConditions(declared.shape)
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
// contract: ReturnType and Parameters take it from there. A parameter of the type Kind of
// put<Kind extends Type> has what the constraint has.
func (analyzer *Analyzer) signatureHasContract(function *shape) bool {
	if function.signature == nil {
		return false
	}

	found := false

	analyzer.within(function.scope, func() {
		found = slices.ContainsFunc(signatureTypes(function.signature), analyzer.containsContract) ||
			slices.ContainsFunc(function.signature.TypeParameters(), func(parameter *shimast.Node) bool {
				return analyzer.containsContract(parameter.AsTypeParameterDeclaration().Constraint)
			})
	})

	return found
}
