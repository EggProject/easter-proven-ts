package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// conditionalShape resolves Type extends Other ? First : Second, when the
// plugin can tell which of the two it is. A type parameter that stands for a
// union goes through its members one by one, as in the compiler.
func (analyzer *Analyzer) conditionalShape(typeNode *shimast.Node) *shape {
	conditional := typeNode.AsConditionalTypeNode()
	if analyzer.isOpen(conditional.CheckType) || analyzer.isOpen(conditional.ExtendsType) {
		return analyzer.notStructural(typeNode)
	}

	checked := analyzer.shapeOf(conditional.CheckType)

	parameter := analyzer.boundParameter(conditional.CheckType)
	if parameter == nil {
		if resolved, known := analyzer.chosenBranch(typeNode, checked); known {
			return resolved
		}

		return analyzer.notStructural(typeNode)
	}

	resolved, known := eachMember(distributed(checked), func(member *shape) (*shape, bool) {
		var chosen *shape

		found := false

		analyzer.within(analyzer.scope.inner(parameter, member), func() {
			chosen, found = analyzer.chosenBranch(typeNode, member)
		})

		return chosen, found
	})
	if !known {
		return analyzer.notStructural(typeNode)
	}

	return resolved
}

// distributed are the members a conditional type goes through.
func distributed(checked *shape) []*shape {
	switch {
	case checked.kind == shapeNever:
		return nil
	case checked.kind == shapeUnion:
		return checked.members
	case checked.kind == shapeScalar && checked.contract.Primitive == primitiveBoolean:
		return []*shape{literalShape(settings.TrueText), literalShape(settings.FalseText)}
	default:
		return []*shape{checked}
	}
}

// chosenBranch is the type a conditional type stands for, or false when the
// plugin cannot tell.
func (analyzer *Analyzer) chosenBranch(typeNode *shimast.Node, checked *shape) (*shape, bool) {
	conditional := typeNode.AsConditionalTypeNode()
	inferred := map[*shimast.Symbol]*shape{}

	switch analyzer.relatesTo(checked, conditional.ExtendsType, inferred) {
	case related:
		scope := analyzer.scope
		for symbol, stands := range inferred {
			scope = scope.inner(symbol, stands)
		}

		return analyzer.shapeWithin(scope, conditional.TrueType), true
	case notRelated:
		return analyzer.shapeOf(conditional.FalseType), true
	default:
		return nil, false
	}
}

// relatesTo is relates for a written type, which can have places to infer.
// What stands at those places is written into inferred.
func (analyzer *Analyzer) relatesTo(
	source *shape,
	target *shimast.Node,
	inferred map[*shimast.Symbol]*shape,
) relation {
	if !hasInferredPlace(target) && !isAnyFunction(target) {
		return analyzer.relates(source, analyzer.shapeOf(target))
	}

	switch target.Kind {
	case shimast.KindParenthesizedType:
		return analyzer.relatesTo(source, target.AsParenthesizedTypeNode().Type, inferred)
	case shimast.KindInferType:
		return analyzer.infers(source, target.AsInferTypeNode().TypeParameter, inferred)
	case shimast.KindTypeOperator:
		operator := target.AsTypeOperatorNode()
		if operator.Operator != shimast.KindReadonlyKeyword || operator.Type.Kind != shimast.KindArrayType {
			return undecidedRelation
		}

		return analyzer.elementRelatesTo(source, operator.Type.AsArrayTypeNode().ElementType, true, inferred)
	case shimast.KindArrayType:
		return analyzer.elementRelatesTo(source, target.AsArrayTypeNode().ElementType, false, inferred)
	case shimast.KindTypeReference:
		return analyzer.collectionRelatesTo(source, target, inferred)
	case shimast.KindTypeLiteral:
		return analyzer.fieldsRelateTo(source, target, inferred)
	case shimast.KindFunctionType, shimast.KindConstructorType:
		return analyzer.functionRelatesTo(source, target, inferred)
	default:
		return undecidedRelation
	}
}

// hasInferredPlace reports whether infer stands in a type, outside of a
// conditional type inside of it, which has its own places.
func hasInferredPlace(typeNode *shimast.Node) bool {
	return typeNode.Kind == shimast.KindInferType || typeNode.ForEachChild(hasInferredPlace)
}

// infers takes a type for a place to infer. The same name at a second place
// would need the union or the intersection of both.
func (analyzer *Analyzer) infers(
	source *shape,
	parameter *shimast.Node,
	inferred map[*shimast.Symbol]*shape,
) relation {
	symbol := parameter.Symbol()
	if _, found := inferred[symbol]; found || analyzer.incomplete[source] {
		return undecidedRelation
	}

	inferred[symbol] = source

	if constraint := parameter.AsTypeParameterDeclaration().Constraint; constraint != nil {
		return analyzer.relates(source, analyzer.shapeOf(constraint))
	}

	return related
}

// elementRelatesTo compares an array or a tuple with Element[].
func (analyzer *Analyzer) elementRelatesTo(
	source *shape,
	element *shimast.Node,
	isReadonly bool,
	inferred map[*shimast.Symbol]*shape,
) relation {
	switch source.kind {
	case shapeArray, shapeTuple:
		if source.readonly && !isReadonly {
			return notRelated
		}

		return analyzer.relatesTo(unionOf(source.members), element, inferred)
	case shapeScalar, shapeLiteral, shapeTypeof, shapePattern, shapeFunction:
		return notRelated
	default:
		// Every array has a length.
		fields, known := analyzer.objectFields(source)
		if known && !slices.ContainsFunc(fields, func(one *field) bool { return one.name == lengthProperty }) {
			return notRelated
		}

		return undecidedRelation
	}
}

// collectionRelatesTo compares with Array<infer Element> and with the other
// collections of the standard library that are checked structurally.
func (analyzer *Analyzer) collectionRelatesTo(
	source *shape,
	target *shimast.Node,
	inferred map[*shimast.Symbol]*shape,
) relation {
	symbol := resolveTypeSymbol(analyzer.checker, target.AsTypeReferenceNode().TypeName)
	arguments := target.TypeArguments()

	if symbol == nil || len(symbol.Declarations()) == settings.EmptyLength ||
		!isStandardLibraryFile(sourceFileOf(symbol.Declarations()[settings.FirstElement])) {
		return undecidedRelation
	}

	switch symbol.Name() {
	case arrayTypeName, readonlyArrayTypeName:
		return analyzer.elementRelatesTo(
			source, arguments[elementMember], symbol.Name() == readonlyArrayTypeName, inferred)
	default:
		return undecidedRelation
	}
}

// fieldsRelateTo compares an object with { price: infer Price }.
func (analyzer *Analyzer) fieldsRelateTo(
	source *shape,
	target *shimast.Node,
	inferred map[*shimast.Symbol]*shape,
) relation {
	fields, known := analyzer.objectFields(source)
	if !known {
		return undecidedRelation
	}

	result := related

	for _, member := range target.Members() {
		name, named := fieldName(member)
		if !named || member.Kind != shimast.KindPropertySignature || member.QuestionToken() != nil {
			return undecidedRelation
		}

		declared, found := (&shape{fields: fields}).field(name)

		switch {
		case !found || declared.optional || declared.private:
			return notRelated
		default:
			result = bothRelate(result, analyzer.relatesTo(declared.shape, member.Type(), inferred))
		}
	}

	return result
}

// isAnyFunction reports whether a written type is a function that takes any
// arguments: (...values: any) => unknown.
func isAnyFunction(typeNode *shimast.Node) bool {
	return typeNode.Kind == shimast.KindFunctionType || typeNode.Kind == shimast.KindConstructorType
}

// functionRelatesTo compares a function with a function type whose parameters
// are only (...values: any), or places to infer.
func (analyzer *Analyzer) functionRelatesTo(
	source *shape,
	target *shimast.Node,
	inferred map[*shimast.Symbol]*shape,
) relation {
	switch source.kind {
	case shapeScalar, shapeLiteral, shapeTypeof, shapePattern, shapeArray, shapeTuple:
		return notRelated
	case shapeFunction:
	default:
		return undecidedRelation
	}

	signature := source.signature
	if signature == nil || len(signature.TypeParameters()) > settings.EmptyLength ||
		len(target.TypeParameters()) > settings.EmptyLength ||
		isConstructed(signature) != (target.Kind == shimast.KindConstructorType) {
		return undecidedRelation
	}

	for _, parameter := range target.Parameters() {
		if !analyzer.takesParameters(source, parameter, inferred) {
			return undecidedRelation
		}
	}

	result, known := analyzer.functionResult(source)
	if !known {
		if hasInferredPlace(target.Type()) {
			return undecidedRelation
		}

		result = anythingShape()
	}

	if targetResult := target.Type(); hasInferredPlace(targetResult) {
		return analyzer.relatesTo(result, targetResult, inferred)
	}

	if resolved := analyzer.shapeOf(target.Type()); resolved.kind != shapeAnything || resolved.unresolved {
		return undecidedRelation
	}

	return related
}

// isConstructed reports whether a signature is called with new.
func isConstructed(signature *shimast.Node) bool {
	return signature.Kind == shimast.KindConstructorType || isClassLike(signature)
}

// takesParameters compares the parameters of a function with one parameter of
// a function type: ...values: any, ...values: infer Values or this: infer This.
func (analyzer *Analyzer) takesParameters(
	source *shape,
	parameter *shimast.Node,
	inferred map[*shimast.Symbol]*shape,
) bool {
	typeNode := parameter.Type()
	if typeNode == nil {
		return false
	}

	if isThisParameter(parameter) {
		return typeNode.Kind == shimast.KindInferType &&
			analyzer.infers(analyzer.receiverShape(source), typeNode.AsInferTypeNode().TypeParameter, inferred) == related
	}

	if parameter.AsParameterDeclaration().DotDotDotToken == nil {
		return false
	}

	switch typeNode.Kind {
	case shimast.KindAnyKeyword, shimast.KindNeverKeyword:
		return true
	case shimast.KindArrayType:
		return typeNode.AsArrayTypeNode().ElementType.Kind == shimast.KindAnyKeyword
	case shimast.KindInferType:
		values, known := analyzer.parametersShape(source)

		return known && analyzer.infers(values, typeNode.AsInferTypeNode().TypeParameter, inferred) == related
	default:
		return false
	}
}

// signatureParameters are the parameters of a function, or of the constructor
// of a class.
func signatureParameters(signature *shimast.Node) ([]*shimast.Node, bool) {
	if !isClassLike(signature) {
		return signature.Parameters(), true
	}

	for _, member := range signature.Members() {
		if member.Kind == shimast.KindConstructor {
			return member.Parameters(), true
		}
	}

	// A class without a constructor has that of the class it extends.
	return nil, len(extendedBy(signature)) == settings.EmptyLength
}

// parametersShape is the tuple of the parameters of a function.
func (analyzer *Analyzer) parametersShape(function *shape) (*shape, bool) {
	parameters, known := signatureParameters(function.signature)
	members := make([]*shape, settings.EmptyLength, len(parameters))

	for _, parameter := range parameters {
		if isThisParameter(parameter) {
			continue
		}

		declaration := parameter.AsParameterDeclaration()
		if declaration.QuestionToken != nil || declaration.DotDotDotToken != nil || declaration.Initializer != nil ||
			declaration.Type == nil {
			return nil, false
		}

		members = append(members, analyzer.shapeWithin(function.scope, declaration.Type))
	}

	return newShape(shapeTuple, "["+joinedNames(members, argumentSeparator)+"]", members...), known
}

// receiverShape is the type of this in a function: unknown when it names none.
func (analyzer *Analyzer) receiverShape(function *shape) *shape {
	parameters, _ := signatureParameters(function.signature)
	for _, parameter := range parameters {
		if isThisParameter(parameter) {
			return analyzer.shapeWithin(function.scope, parameter.Type())
		}
	}

	return anythingShape()
}

// functionResult is what a function returns, or the instance a class makes.
func (analyzer *Analyzer) functionResult(function *shape) (*shape, bool) {
	signature := function.signature
	if isClassLike(signature) {
		return analyzer.classShape(signature), true
	}

	if signature.Type() == nil {
		return nil, false
	}

	return analyzer.shapeWithin(function.scope, signature.Type()), true
}
