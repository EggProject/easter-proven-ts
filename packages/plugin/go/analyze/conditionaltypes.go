package analyze

import (
	"maps"
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// conditionalShape resolves Type extends Other ? First : Second, when the
// plugin can tell which of the two it is. A type parameter that stands for a
// union goes through its members one by one, as in the compiler.
func (analyzer *Analyzer) conditionalShape(typeNode *shimast.Node) *shape {
	resolved := analyzer.resolvedConditional(typeNode)
	if slices.ContainsFunc(flattened(resolved), analyzer.isFunctionWithCondition) {
		// Nothing proves a function against the conditions of a function type yet.
		return analyzer.notStructural(typeNode)
	}

	return resolved
}

func (analyzer *Analyzer) isFunctionWithCondition(current *shape) bool {
	return current.kind == shapeFunction && !analyzer.isContractFree(current, map[*shape]bool{})
}

func (analyzer *Analyzer) resolvedConditional(typeNode *shimast.Node) *shape {
	conditional := typeNode.AsConditionalTypeNode()
	if analyzer.isOpen(conditional.CheckType) || analyzer.isOpen(conditional.ExtendsType) {
		return analyzer.notStructural(typeNode)
	}

	checked := analyzer.shapeOf(conditional.CheckType)
	declared := analyzer.checkerTypeOf(conditional.CheckType)

	parameter := analyzer.boundParameter(conditional.CheckType)
	if parameter == nil {
		if resolved, known := analyzer.chosenBranch(typeNode, checked, declared); known {
			return resolved
		}

		return analyzer.notStructural(typeNode)
	}

	resolved, known := analyzer.eachMember(distributed(checked), func(member *shape) (*shape, bool) {
		var chosen *shape

		found := false
		one := analyzer.checkerMember(member, declared)

		analyzer.within(analyzer.scope.innerOf(parameter, member, one), func() {
			chosen, found = analyzer.chosenBranch(typeNode, member, one)
		})

		return chosen, found
	})
	if !known {
		return analyzer.notStructural(typeNode)
	}

	return resolved
}

// distributed are the members a conditional type goes through: those of a union
// and of the unions inside of it, and the two values of boolean.
func distributed(checked *shape) []*shape {
	switch {
	case checked.kind == shapeNever:
		return nil
	case checked.kind == shapeUnion:
		var members []*shape
		for _, member := range flattened(checked) {
			members = append(members, distributed(member)...)
		}

		return members
	case checked.kind == shapeScalar && checked.contract.Primitive == primitiveBoolean:
		return []*shape{literalShape(settings.TrueText), literalShape(settings.FalseText)}
	default:
		return []*shape{checked}
	}
}

// flattened are the members of a union and of the unions inside of it.
func flattened(current *shape) []*shape {
	if current.kind != shapeUnion {
		return []*shape{current}
	}

	members := make([]*shape, settings.EmptyLength, len(current.members))
	for _, member := range current.members {
		members = append(members, flattened(member)...)
	}

	return members
}

// chosenBranch is the type a conditional type stands for, or false when the
// plugin cannot tell.
func (analyzer *Analyzer) chosenBranch(
	typeNode *shimast.Node, checked *shape, declared *shimchecker.Type,
) (*shape, bool) {
	conditional := typeNode.AsConditionalTypeNode()
	inferred := map[*shimast.Symbol]*shape{}

	known := analyzer.checkerRelation(declared, conditional.ExtendsType)
	if known == undecidedRelation || known == related && analyzer.containsContract(conditional.ExtendsType) {
		// To the checker number extends PositiveNumber.
		known = analyzer.relatesTo(checked, conditional.ExtendsType, inferred)
	}

	switch known {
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
	if !hasInferredPlace(target) && !isFunctionOrConstructorType(target) {
		return analyzer.relates(source, analyzer.shapeOf(target))
	}

	switch target.Kind {
	case shimast.KindParenthesizedType:
		return analyzer.relatesTo(source, target.AsParenthesizedTypeNode().Type, inferred)
	case shimast.KindInferType:
		return analyzer.infers(source, target.AsInferTypeNode().TypeParameter, inferred)
	case shimast.KindTypeLiteral:
		return analyzer.fieldsRelateTo(source, target, inferred)
	case shimast.KindFunctionType, shimast.KindConstructorType:
		return analyzer.functionRelatesTo(source, target, inferred)
	case shimast.KindTupleType:
		return analyzer.positionsRelateTo(source, target, inferred)
	default:
		return analyzer.referenceRelatesTo(source, target, inferred)
	}
}

// referenceRelatesTo is relatesTo for a use of a generic declaration and for a list.
func (analyzer *Analyzer) referenceRelatesTo(
	source *shape,
	target *shimast.Node,
	inferred map[*shimast.Symbol]*shape,
) relation {
	if arguments, known := analyzer.argumentsLike(target, source); known {
		return analyzer.argumentsRelateTo(arguments, target.TypeArguments(), inferred)
	}

	return analyzer.elementRelatesTo(source, analyzer.writtenArrayOf(target), inferred)
}

// argumentsLike are the type arguments of a type when it is a use of the generic
// declaration that a written type names: those of Wrapper<Item> for Wrapper<infer Value>.
func (analyzer *Analyzer) argumentsLike(written *shimast.Node, current *shape) ([]*shape, bool) {
	if written.Kind != shimast.KindTypeReference || analyzer.incomplete[current] {
		return nil, false
	}

	switch {
	case current.promised != nil:
		return []*shape{current.promised}, analyzer.promisedType(written) != nil
	case current.kind == shapeMap || current.kind == shapeSet:
		// The members of the collection are its type arguments.
		return current.members, analyzer.shapeOf(written).kind == current.kind
	case current.use == nil || !keepsArguments(current.use.declaration):
		return nil, false
	default:
		return analyzer.argumentsOfUse(written, current)
	}
}

// argumentsOfUse is argumentsLike for a generic declaration of the project.
func (analyzer *Analyzer) argumentsOfUse(written *shimast.Node, current *shape) ([]*shape, bool) {
	symbol := resolveTypeSymbol(analyzer.checker, written.AsTypeReferenceNode().TypeName)
	if symbol == nil || !slices.Contains(symbol.Declarations(), current.use.declaration) {
		return nil, false
	}

	count := len(written.TypeArguments())

	parameters := current.use.declaration.TypeParameters()
	if len(parameters) < count {
		return nil, false
	}

	arguments := make([]*shape, settings.EmptyLength, count)
	for _, parameter := range parameters[:count] {
		arguments = append(arguments, current.use.parameters[parameter.Symbol()])
	}

	return arguments, true
}

// keepsArguments reports whether TypeScript can tell the type arguments of a use of a generic
// declaration from the type itself: a conditional type leaves only its result.
func keepsArguments(declaration *shimast.Node) bool {
	if !isTypeAlias(declaration) {
		return true
	}

	switch withoutTypeParentheses(declaration.Type()).Kind {
	case shimast.KindTypeLiteral, shimast.KindMappedType, shimast.KindArrayType, shimast.KindTupleType,
		shimast.KindUnionType, shimast.KindFunctionType, shimast.KindConstructorType:
		return true
	default:
		return false
	}
}

func withoutTypeParentheses(typeNode *shimast.Node) *shimast.Node {
	for typeNode.Kind == shimast.KindParenthesizedType {
		typeNode = typeNode.AsParenthesizedTypeNode().Type
	}

	return typeNode
}

// argumentsRelateTo compares the type arguments of two uses of one generic declaration,
// as TypeScript infers from them. How a declaration uses a type parameter is not looked
// at, so an argument that is written out has to be the same type.
func (analyzer *Analyzer) argumentsRelateTo(
	sources []*shape,
	targets []*shimast.Node,
	inferred map[*shimast.Symbol]*shape,
) relation {
	for index, target := range targets {
		if !hasInferredPlace(target) {
			if !analyzer.isSameType(sources[index], analyzer.shapeOf(target)) {
				return undecidedRelation
			}
		} else if analyzer.relatesTo(sources[index], target, inferred) != related {
			return undecidedRelation
		}
	}

	return related
}

// isSameType reports whether two shapes are known to stand for one type. The shapes of two
// types that the plugin does not read look the same.
func (analyzer *Analyzer) isSameType(first, second *shape) bool {
	return first == second && first.use == nil || analyzer.identityOf(first) == analyzer.identityOf(second) &&
		!hidesType(first, map[*shape]bool{})
}

// hidesType reports whether a type that the plugin does not read stands in a shape. A
// declared object is identified by its declaration and its type arguments, so what else
// stands in it does not count.
func hidesType(current *shape, seen map[*shape]bool) bool {
	if seen[current] {
		return false
	}

	seen[current] = true

	if current.kind == shapeObject && !current.inferred {
		return current.use != nil && slices.ContainsFunc(
			slices.Collect(maps.Values(current.use.parameters)),
			func(stands *shape) bool { return hidesType(stands, seen) },
		)
	}

	return current.unresolved && !isIdentified(current) || slices.ContainsFunc(current.fields, func(one *field) bool {
		return hidesType(one.shape, seen)
	}) || slices.ContainsFunc(current.members, func(member *shape) bool {
		return hidesType(member, seen)
	})
}

// isIdentified reports whether the annotation of a type that the plugin does not read tells
// which type it is. The checker drops a condition, so there may be none in it.
func isIdentified(current *shape) bool {
	return current.contractFree && current.written != nil && !current.dependent
}

// awaitedShape is what await gives for a value of a type: Awaited of the standard
// library. It reports false when the object can have a then that is not followed.
func (analyzer *Analyzer) awaitedShape(current *shape) (*shape, bool) {
	return analyzer.awaitedWithin(current, map[*shape]bool{})
}

// awaitedWithin is awaitedShape. A type that is awaited again inside of itself, such as
// type Next = Promise<Next>, never gives a value, and TypeScript refuses it.
func (analyzer *Analyzer) awaitedWithin(current *shape, awaiting map[*shape]bool) (*shape, bool) {
	if awaiting[current] {
		return nil, false
	}

	awaiting[current] = true
	defer delete(awaiting, current)

	switch {
	case current.promised != nil:
		return analyzer.awaitedWithin(current.promised, awaiting)
	case current.kind == shapeUnion:
		return analyzer.eachMember(current.members, func(member *shape) (*shape, bool) {
			return analyzer.awaitedWithin(member, awaiting)
		})
	case isPrimitiveShape(current) || current.isList():
		return current, true
	default:
		return analyzer.givenByThen(current, awaiting)
	}
}

// givenByThen is awaitedWithin for an object, which has a then of its own or none.
func (analyzer *Analyzer) givenByThen(current *shape, awaiting map[*shape]bool) (*shape, bool) {
	fields, known := analyzer.objectFields(current)
	then := fieldNamed(fields, thenMethod)

	switch {
	case current.kind == shapeMap, current.kind == shapeSet, current.kind == shapeFunction:
		return current, true
	case then == nil:
		return current, known || analyzer.hidesNoThen(current) ||
			analyzer.isContractFree(current, map[*shape]bool{})
	case then.optional, isPrimitiveShape(then.shape), then.shape.isList():
		// Awaited asks for a then that can be called, and gives the object itself otherwise.
		return current, true
	case then.shape.kind != shapeFunction:
		return freeShape(), !analyzer.mayHaveConditions(current)
	case !analyzer.mayHaveConditions(then.shape):
		return freeShape(), true
	default:
		return analyzer.givenToCallback(then.shape, awaiting)
	}
}

// hidesNoThen reports whether the checker knows of no then in an object of which the shape
// leaves members out, such as a getter.
func (analyzer *Analyzer) hidesNoThen(current *shape) bool {
	if current.kind != shapeObject || current.declaration == nil || current.declaration.Symbol() == nil {
		return false
	}

	declared := analyzer.checker.GetDeclaredTypeOfSymbol(current.declaration.Symbol())

	return declared != nil && analyzer.checker.GetPropertyOfType(declared, thenMethod) == nil
}

// givenToCallback is what an object with a then gives: the first parameter of the callback
// that its then takes, awaited again, as Awaited of the standard library reads it.
func (analyzer *Analyzer) givenToCallback(then *shape, awaiting map[*shape]bool) (*shape, bool) {
	callback := analyzer.firstParameter(then)
	if callback == nil {
		return nil, false
	}

	given := analyzer.firstParameter(callback)
	if given == nil {
		return nil, false
	}

	return analyzer.awaitedWithin(given, awaiting)
}

// firstParameter is the type of the first parameter of a function with one plain signature,
// or nil.
func (analyzer *Analyzer) firstParameter(function *shape) *shape {
	if function.kind != shapeFunction || function.signature == nil ||
		len(function.signature.TypeParameters()) > settings.EmptyLength ||
		len(function.signature.Parameters()) == settings.EmptyLength {
		return nil
	}

	parameter := function.signature.Parameters()[settings.FirstElement]
	declared := parameter.AsParameterDeclaration()

	if declared.DotDotDotToken != nil || declared.QuestionToken != nil || declared.Type == nil ||
		isThisParameter(parameter) {
		return nil
	}

	return analyzer.shapeWithin(function.scope, declared.Type)
}

// hasInferredPlace reports whether infer stands anywhere in a type. The places of a
// conditional type inside of it count too: that type stays undecided then.
func hasInferredPlace(typeNode *shimast.Node) bool {
	return typeNode.Kind == shimast.KindInferType || typeNode.ForEachChild(hasInferredPlace)
}

// infers takes a type for a place to infer. The same name at a second place needs the union
// or the intersection of both, unless they are the same.
func (analyzer *Analyzer) infers(
	source *shape,
	parameter *shimast.Node,
	inferred map[*shimast.Symbol]*shape,
) relation {
	if analyzer.incomplete[source] {
		return undecidedRelation
	}

	symbol := parameter.Symbol()
	if earlier, found := inferred[symbol]; found {
		if analyzer.isSameType(earlier, source) {
			return related
		}

		return undecidedRelation
	}

	inferred[symbol] = source

	if constraint := parameter.AsTypeParameterDeclaration().Constraint; constraint != nil {
		return analyzer.relates(source, analyzer.shapeOf(constraint))
	}

	return related
}

// writtenArray is an array type as it is written: Element[], readonly Element[],
// Array<Element> or ReadonlyArray<Element>.
type writtenArray struct {
	// element is nil for a type that is no array.
	element  *shimast.Node
	readonly bool
}

func (analyzer *Analyzer) writtenArrayOf(typeNode *shimast.Node) writtenArray {
	switch typeNode.Kind {
	case shimast.KindArrayType:
		return writtenArray{element: typeNode.AsArrayTypeNode().ElementType, readonly: false}
	case shimast.KindTypeOperator:
		operator := typeNode.AsTypeOperatorNode()
		if operator.Operator == shimast.KindReadonlyKeyword && operator.Type.Kind == shimast.KindArrayType {
			return writtenArray{element: operator.Type.AsArrayTypeNode().ElementType, readonly: true}
		}
	case shimast.KindTypeReference:
		return analyzer.referencedArray(typeNode)
	default:
	}

	return writtenArray{element: nil, readonly: false}
}

// referencedArray is writtenArrayOf for Array<Element> and
// ReadonlyArray<Element> of the standard library.
func (analyzer *Analyzer) referencedArray(typeNode *shimast.Node) writtenArray {
	symbol := resolveTypeSymbol(analyzer.checker, typeNode.AsTypeReferenceNode().TypeName)
	isArray := symbol != nil && (symbol.Name() == arrayTypeName || symbol.Name() == readonlyArrayTypeName) &&
		len(symbol.Declarations()) > settings.EmptyLength &&
		isStandardLibraryFile(sourceFileOf(symbol.Declarations()[settings.FirstElement]))

	if !isArray {
		return writtenArray{element: nil, readonly: false}
	}

	return writtenArray{
		element:  typeNode.TypeArguments()[elementMember],
		readonly: symbol.Name() == readonlyArrayTypeName,
	}
}

// elementRelatesTo compares an array or a tuple with a written array type.
func (analyzer *Analyzer) elementRelatesTo(
	source *shape,
	target writtenArray,
	inferred map[*shimast.Symbol]*shape,
) relation {
	switch {
	case target.element == nil:
		return undecidedRelation
	case source.kind != shapeArray && source.kind != shapeTuple:
		return analyzer.relatesToNoElements(source)
	case source.readonly && !target.readonly:
		return notRelated
	default:
		return analyzer.relatesTo(analyzer.unionOf(source.members), target.element, inferred)
	}
}

// positionsRelateTo compares a tuple with a written one, position by position.
func (analyzer *Analyzer) positionsRelateTo(
	source *shape, target *shimast.Node, inferred map[*shimast.Symbol]*shape,
) relation {
	elements := target.Elements()
	if source.kind != shapeTuple || len(source.members) != len(elements) || source.readonly {
		return undecidedRelation
	}

	result := related

	for index, element := range elements {
		elementType, fixed := fixedTupleElement(element)
		if !fixed {
			return undecidedRelation
		}

		result = bothRelate(result, analyzer.relatesTo(source.members[index], elementType, inferred))
	}

	return result
}

// relatesToNoElements is the relation to an array type of what is no array and
// no tuple itself.
func (analyzer *Analyzer) relatesToNoElements(source *shape) relation {
	if isPrimitiveShape(source) || source.kind == shapeFunction {
		return notRelated
	}

	// Every array has a length.
	if fields, known := analyzer.objectFields(source); known && fieldNamed(fields, lengthProperty) == nil {
		return notRelated
	}

	return undecidedRelation
}

// fieldsRelateTo compares an object with { price: infer Price }.
func (analyzer *Analyzer) fieldsRelateTo(
	source *shape,
	target *shimast.Node,
	inferred map[*shimast.Symbol]*shape,
) relation {
	if isNullish(source) {
		return notRelated
	}

	fields, known := analyzer.objectFields(source)
	if isPrimitiveShape(source) && primitiveOf(source) == settings.StringName {
		fields, known = analyzer.fieldsOfText(target)
	}

	if !known {
		return undecidedRelation
	}

	return combined(target.Members(), related, bothRelate, func(member *shimast.Node) relation {
		return analyzer.fieldRelatesTo(fields, member, inferred)
	})
}

// fieldsOfText are the fields of a string that a written object type can ask for: only its
// length is followed.
func (analyzer *Analyzer) fieldsOfText(target *shimast.Node) ([]*field, bool) {
	contract, _ := primitiveCondition(shimast.KindNumberKeyword)
	length := &field{
		name: lengthProperty, shape: analyzer.scalarShape(contract), optional: false, readonly: true,
		private: false, numeric: false, method: false, computed: false, inferred: false,
	}

	return []*field{length}, all(target.Members(), func(member *shimast.Node) bool {
		name, _ := analyzer.fieldName(member)

		return name == lengthProperty
	})
}

// fieldRelatesTo compares the field of the same name with one field of a
// written object type.
func (analyzer *Analyzer) fieldRelatesTo(
	fields []*field,
	member *shimast.Node,
	inferred map[*shimast.Symbol]*shape,
) relation {
	name, named := analyzer.fieldName(member)
	if !named || member.Kind != shimast.KindPropertySignature {
		return undecidedRelation
	}

	declared := fieldNamed(fields, name)
	if member.QuestionToken() != nil {
		return analyzer.optionalRelatesTo(declared, member.Type(), inferred)
	}

	if declared == nil && analyzer.isMemberOfObject(name) {
		return undecidedRelation
	}

	if declared == nil || declared.optional || declared.private {
		return notRelated
	}

	return analyzer.relatesTo(declared.shape, member.Type(), inferred)
}

// optionalRelatesTo is fieldRelatesTo for { price?: infer Price }. Without a field there is
// nothing to infer from.
func (analyzer *Analyzer) optionalRelatesTo(
	declared *field, written *shimast.Node, inferred map[*shimast.Symbol]*shape,
) relation {
	if declared == nil || declared.private {
		return undecidedRelation
	}

	return analyzer.relatesTo(analyzer.withoutUndefined(declared.shape), written, inferred)
}

// isFunctionOrConstructorType reports whether a written type is one of a function or of a
// constructor.
func isFunctionOrConstructorType(typeNode *shimast.Node) bool {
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
		if analyzer.takesArguments(source, target, inferred) {
			return analyzer.resultRelatesTo(source, target.Type(), inferred)
		}

		return undecidedRelation
	default:
		return undecidedRelation
	}
}

// takesArguments compares how a function is called with a written function type.
func (analyzer *Analyzer) takesArguments(
	source *shape,
	target *shimast.Node,
	inferred map[*shimast.Symbol]*shape,
) bool {
	signature := source.signature
	if signature == nil || len(signature.TypeParameters()) > settings.EmptyLength ||
		len(target.TypeParameters()) > settings.EmptyLength ||
		isConstructed(signature) != (target.Kind == shimast.KindConstructorType) ||
		isAbstract(signature) && !isAbstract(target) ||
		mayNeedMore(signature, target) {
		return false
	}

	return !slices.ContainsFunc(target.Parameters(), func(parameter *shimast.Node) bool {
		return !analyzer.takesParameters(source, parameter, inferred)
	})
}

// mayNeedMore reports whether a function can need more arguments than a written
// function type gives it.
func mayNeedMore(signature, target *shimast.Node) bool {
	if slices.ContainsFunc(target.Parameters(), isRestParameter) {
		return false
	}

	if isClassLike(signature) {
		return true
	}

	needed, given := argumentParameters(signature), argumentParameters(target)

	return slices.ContainsFunc(
		needed[min(len(given), len(needed)):],
		func(parameter *shimast.Node) bool {
			return parameter.QuestionToken() == nil && parameter.Initializer() == nil && !isRestParameter(parameter)
		},
	)
}

// resultRelatesTo compares what a function returns with a written type, which
// is unknown or any when it has no place to infer.
func (analyzer *Analyzer) resultRelatesTo(
	source *shape,
	written *shimast.Node,
	inferred map[*shimast.Symbol]*shape,
) relation {
	if hasInferredPlace(written) {
		result, known := analyzer.functionResult(source)
		if !known {
			return undecidedRelation
		}

		return analyzer.relatesTo(result, written, inferred)
	}

	if resolved := analyzer.shapeOf(written); resolved.kind != shapeAnything || resolved.unresolved {
		return undecidedRelation
	}

	return related
}

// isAbstract reports whether a class, or a type of one, cannot be called with new.
func isAbstract(signature *shimast.Node) bool {
	return signature.ModifierFlags()&shimast.ModifierFlagsAbstract != noFlags
}

// isConstructed reports whether a signature is called with new.
func isConstructed(signature *shimast.Node) bool {
	return signature.Kind == shimast.KindConstructorType || signature.Kind == shimast.KindConstructSignature ||
		isClassLike(signature)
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
		return typeNode.Kind == shimast.KindInferType && analyzer.infers(
			analyzer.receiverShape(source), typeNode.AsInferTypeNode().TypeParameter, inferred) == related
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
// of a class. TypeScript infers from the last overload.
func signatureParameters(signature *shimast.Node) ([]*shimast.Node, bool) {
	if !isClassLike(signature) {
		return signature.Parameters(), true
	}

	var last *shimast.Node

	for _, member := range signature.Members() {
		if member.Kind == shimast.KindConstructor && (last == nil || member.Body() == nil) {
			last = member
		}
	}

	if last != nil {
		return last.Parameters(), true
	}

	// A class without a constructor has that of the class it extends.
	return nil, len(heritageOf(signature)) == settings.EmptyLength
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

// resultWhenCalled is functionResult for a function that another one calls. What a function with
// type parameters of its own returns depends on what it gets.
func (analyzer *Analyzer) resultWhenCalled(function *shape) (*shape, bool) {
	if len(function.signature.TypeParameters()) > settings.EmptyLength {
		return nil, false
	}

	return analyzer.functionResult(function)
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
