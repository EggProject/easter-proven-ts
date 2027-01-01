package analyze

import (
	"encoding/json"
	"math/big"
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// shapeKind is what a declared type asks of a value at runtime and in proofs.
type shapeKind int

// The kinds of shapes. shapeAnything has no check: any, unknown, a type
// parameter inside of its own declaration, and types declared outside the
// project. shapeUnsupported is a type that mentions a library contract where the
// plugin cannot check it, such as Promise<PositiveOrZeroNumber>: the obligations
// of such a value are CP200.
const (
	shapeAnything shapeKind = iota
	shapeScalar
	shapeLiteral
	shapeTypeof
	shapeObject
	shapeArray
	shapeTuple
	shapeUnion
	shapeIntersection
	shapeMap
	shapeSet
	shapeFunction
	shapeNonPrimitive
	// shapeNonNullish is {}: every value but null and undefined.
	shapeNonNullish
	// shapeInstance is an instance of a class of the standard library.
	shapeInstance
	// shapePattern is a text that a template literal type describes.
	shapePattern
	// shapeNever has no value.
	shapeNever
	shapeUnsupported
)

// shape is the structure of a declared type: a scalar condition (a library
// contract or a bare number, string or boolean), a literal, an object with
// its fields, an array or tuple with its elements, a union or intersection
// with its members, or a Map or Set with its keys and values.
type shape struct {
	// contract is the condition of a scalar.
	contract *Contract
	// indexed is the type of the values under the keys of a Record or an index
	// signature, or nil. They are not proven; the ownership rules read it.
	indexed *shape
	// signatures are the index signatures that are not for every name.
	signatures []*signatureShape
	// declaration is the type alias, interface or class a named shape comes from.
	declaration *shimast.Node
	// signature is the declaration of what a function takes and returns, and
	// scope what the type parameters in it stand for.
	signature *shimast.Node
	scope     *typeScope
	// use is what the type parameters of a generic declaration stand for in a use of it.
	use *typeScope
	// walked is the type of what an Iterable or an Iterator of the standard library gives.
	walked *shape
	// either are the members of a union with one whose structure is not read, which has no other trace.
	either []*shape
	// promised is the type argument of a Promise or a PromiseLike of the standard library.
	promised *shape
	// weak are the key and the value of a WeakMap, or the element of a WeakSet. Nobody can
	// list what they hold, so no check at run time reads it.
	weak []*shape
	// reference is a generic type with its type arguments whose structure is not read:
	// Promise<Item>, Box<Item>.
	reference *shimast.Node
	// packaged is a type of a package where it is used: its functions are read, and no other member.
	packaged *packagedType
	// written is the annotation of a type whose structure is not read, or of an object type
	// without a name.
	written *shimast.Node
	// enumeration is the enum that the value is a member of, or nil. TypeScript tells such a
	// value from the same literal or number written out, and from that of another enum.
	enumeration *shimast.Node
	// name is the type as messages show it: Item, readonly Item[], Item | undefined.
	name string
	// literal is the JavaScript text of a literal type ("open", 1, true, null,
	// undefined), or the typeof name of a shapeTypeof (bigint, symbol).
	literal string
	// texts are the texts around the places of a shapePattern, which are its members.
	texts []string
	// fields are the fields of an object, in declaration order.
	fields []*field
	// setters are the fields of an object whose set asks for more than the field shows.
	setters []*field
	// members are the members of a union or intersection, the elements of a
	// tuple, the element of an array or Set, or the key and value of a Map.
	members []*shape
	kind    shapeKind
	// dependent is set when a type parameter in written stands for a type argument, which
	// the annotation does not show.
	dependent bool
	// inferred marks the type of an object literal, which nothing written declares.
	inferred bool
	// readonly marks readonly T[], ReadonlyArray<T> and readonly tuples.
	readonly bool
	// unresolved marks a shapeAnything for a type the plugin does not know,
	// unlike any and unknown.
	unresolved bool
	// contractFree marks an unresolved shape whose written type has no contract.
	contractFree bool
	// open marks an object type with more members than its fields: an index
	// signature, a symbol as a name, or a type it extends that is not known.
	open bool
	// void marks the type void: its values are those of undefined, but it does not
	// extend undefined.
	void bool
	// outside marks a class declared outside the project (outsideClass), whose
	// structure is not read.
	outside bool
	// fixed marks a type whose structure is not read, and that TypeScript shows
	// as readonly all the way down (readonlyThroughout).
	fixed bool
	// unfollowed marks the type of a field of an object that the plugin does not follow.
	unfollowed bool
	// partlyIndexed is set when indexed is only for the names of signatures.
	partlyIndexed bool
	// writableKeys is set when an index signature lets code write under a key.
	writableKeys bool
}

// field is one field of an object shape.
type field struct {
	shape    *shape
	name     string
	optional bool
	readonly bool
	// private marks a private or protected member of a class, which is no key
	// of its type.
	private bool
	// numeric marks a field whose name is written as a number, which is the key
	// of its type then: 5, not "5".
	numeric bool
	// method marks a method: no declaration can make it readonly.
	method bool
	// computed marks the get of a class. It checks what it returns itself, so the check of an
	// object reads it only when the object holds a value of its own under the name.
	computed bool
	// inferred marks a field of a class that has no annotation: its type is that of what is
	// stored in it first.
	inferred bool
}

// The positions of the members of a Map shape and of the element of an array
// or Set shape.
const (
	elementMember = 0
	keyMember     = 0
	valueMember   = 1
	// mapMembers and singleMember are the numbers of type arguments of
	// Map<Key, Value> and of Array<Element> or Set<Element>.
	mapMembers   = 2
	singleMember = 1
)

// The standard library types whose shape is structural.
const (
	arrayTypeName         = "Array"
	readonlyArrayTypeName = "ReadonlyArray"
	mapTypeName           = "Map"
	readonlyMapTypeName   = "ReadonlyMap"
	recordTypeName        = "Record"
	unionSeparator        = " | "
	intersectionSeparator = " & "
	setTypeName           = "Set"
	readonlySetTypeName   = "ReadonlySet"
)

// anythingShape is the shape of a type that asks for no check.
func anythingShape() *shape { return newShape(shapeAnything, "unknown") }

func newShape(kind shapeKind, name string, members ...*shape) *shape {
	return &shape{
		kind: kind, name: name, members: members, contract: nil, declaration: nil, reference: nil, written: nil,
		dependent: false, literal: "", texts: nil, fields: nil, setters: nil, signature: nil,
		scope: nil, use: nil, promised: nil, walked: nil, either: nil, weak: nil,
		inferred: false, readonly: false, unresolved: false,
		open: false, contractFree: false, enumeration: nil, void: false, indexed: nil, signatures: nil,
		partlyIndexed: false, writableKeys: false, outside: false, packaged: nil, fixed: false,
		unfollowed: false,
	}
}

// element is the element shape of an array or Set.
func (current *shape) element() *shape { return current.members[elementMember] }

// shapeOf resolves a type annotation to its shape.
func (analyzer *Analyzer) shapeOf(typeNode *shimast.Node) *shape {
	if typeNode == nil {
		return anythingShape()
	}

	resolvedAnnotations := analyzer.resolvedAnnotations()
	if known, found := resolvedAnnotations[typeNode]; found {
		return known
	}

	resolved := analyzer.confirmed(typeNode, analyzer.whole(func() *shape { return analyzer.resolveShape(typeNode) }))
	if (resolved.kind == shapeAnything || resolved.kind == shapeUnsupported) && !resolved.fixed {
		resolved.fixed = analyzer.readonlyThroughout(analyzer.checker.GetTypeAtLocation(typeNode))
	}

	if resolved.written == nil && needsAnnotation(resolved) {
		resolved.written, resolved.dependent = typeNode, analyzer.isScoped(typeNode)
	}

	resolvedAnnotations[typeNode] = resolved

	return resolved
}

// whole runs resolve, and ends the shapes that still wait for one another after
// the outermost one.
func (analyzer *Analyzer) whole(resolve func() *shape) *shape {
	analyzer.depth++
	resolved := resolve()
	analyzer.depth--

	if analyzer.depth == settings.EmptyLength {
		analyzer.giveUpWaiting()
		analyzer.mergeObjects()
	}

	return resolved
}

// needsAnnotation reports whether only the annotation of a type tells what its shape leaves
// out.
func needsAnnotation(resolved *shape) bool {
	return hidesParts(resolved) || resolved.kind == shapeObject && resolved.declaration == nil
}

// hidesParts reports whether a type shows nothing of the objects that its values are.
func hidesParts(declared *shape) bool {
	return declared.kind == shapeAnything || declared.kind == shapeUnsupported || declared.kind == shapeNonPrimitive
}

// resolveShape resolves a type annotation that is not resolved yet.
func (analyzer *Analyzer) resolveShape(typeNode *shimast.Node) *shape {
	if contract := analyzer.contractOf(typeNode); contract != nil {
		return analyzer.scalarShape(contract)
	}

	if contract, found := primitiveCondition(typeNode.Kind); found {
		return analyzer.scalarShape(contract)
	}

	if resolve, found := analyzer.shapeResolvers()[typeNode.Kind]; found {
		return resolve(typeNode)
	}

	return analyzer.notStructural(typeNode)
}

// shapeResolvers resolves each kind of type annotation the plugin checks
// structurally.
func (analyzer *Analyzer) shapeResolvers() map[shimast.Kind]func(typeNode *shimast.Node) *shape {
	undefinedShape := func(*shimast.Node) *shape { return literalShape(undefinedText) }
	voidShape := func(*shimast.Node) *shape {
		resolved := literalShape(undefinedText)
		resolved.name = voidName
		resolved.void = true

		return resolved
	}

	return map[shimast.Kind]func(typeNode *shimast.Node) *shape{
		shimast.KindParenthesizedType: func(typeNode *shimast.Node) *shape {
			return analyzer.shapeOf(typeNode.AsParenthesizedTypeNode().Type)
		},
		shimast.KindTypeOperator:     analyzer.typeOperatorShape,
		shimast.KindArrayType:        analyzer.arrayTypeShape,
		shimast.KindTupleType:        analyzer.tupleShape,
		shimast.KindUnionType:        analyzer.unionShape,
		shimast.KindIntersectionType: analyzer.intersectionShape,
		shimast.KindLiteralType:      analyzer.literalTypeShape,
		shimast.KindUndefinedKeyword: undefinedShape,
		shimast.KindVoidKeyword:      voidShape,
		shimast.KindNullKeyword:      func(*shimast.Node) *shape { return literalShape("null") },
		shimast.KindBigIntKeyword:    func(*shimast.Node) *shape { return typeofShape(bigIntegerName) },
		shimast.KindSymbolKeyword:    func(*shimast.Node) *shape { return typeofShape(symbolName) },
		shimast.KindObjectKeyword: func(*shimast.Node) *shape {
			return newShape(shapeNonPrimitive, "object")
		},
		shimast.KindFunctionType:                analyzer.functionTypeShape,
		shimast.KindConstructorType:             analyzer.functionTypeShape,
		shimast.KindTypeLiteral:                 analyzer.typeLiteralShape,
		shimast.KindTypeReference:               analyzer.referenceShape,
		shimast.KindAnyKeyword:                  func(*shimast.Node) *shape { return anythingShape() },
		shimast.KindUnknownKeyword:              func(*shimast.Node) *shape { return anythingShape() },
		shimast.KindNeverKeyword:                func(*shimast.Node) *shape { return newShape(shapeNever, "never") },
		shimast.KindImportType:                  analyzer.referenceShape,
		shimast.KindTypeQuery:                   analyzer.valueTypeShape,
		shimast.KindThisType:                    analyzer.thisShape,
		shimast.KindMappedType:                  analyzer.mappedShape,
		shimast.KindConditionalType:             analyzer.conditionalShape,
		shimast.KindIndexedAccessType:           analyzer.indexedAccessShape,
		shimast.KindTemplateLiteralType:         analyzer.templateShape,
		shimast.KindExpressionWithTypeArguments: analyzer.referenceShape,
	}
}

// scalarShape returns the one shape of a library contract or bare primitive,
// so that every module has one check helper for it.
func (analyzer *Analyzer) scalarShape(contract *Contract) *shape {
	if known, found := analyzer.scalarShapes[contract.Name]; found {
		return known
	}

	resolved := newShape(shapeScalar, contract.Name)
	resolved.contract = contract
	analyzer.scalarShapes[contract.Name] = resolved

	return resolved
}

// typeofShape is a primitive type that only typeof tells: bigint or symbol.
func typeofShape(name string) *shape {
	resolved := newShape(shapeTypeof, name)
	resolved.literal = name

	return resolved
}

func literalShape(text string) *shape {
	resolved := newShape(shapeLiteral, text)
	resolved.literal = text

	return resolved
}

// notStructural is the shape of a type the plugin does not check
// structurally: nothing to check, or CP200 when a library contract is in it.
func (analyzer *Analyzer) notStructural(typeNode *shimast.Node) *shape {
	resolved := unresolvedShape()
	if analyzer.containsContract(typeNode) {
		resolved = newShape(shapeUnsupported, nodeText(sourceFileOf(typeNode), typeNode))
	} else {
		resolved.contractFree = !analyzer.isOpen(typeNode) && analyzer.thisIn(typeNode) == nil
	}

	if typeNode.Kind == shimast.KindTypeReference && len(typeNode.TypeArguments()) > settings.EmptyLength &&
		!analyzer.isScoped(typeNode) {
		resolved.reference = typeNode
	}

	return resolved
}

// outsideShape is the shape of a type declared outside the project.
func (analyzer *Analyzer) outsideShape(typeNode *shimast.Node) *shape {
	resolved := analyzer.notStructural(typeNode)
	resolved.outside = analyzer.outsideClass(analyzer.checker.GetTypeAtLocation(typeNode))

	return resolved
}

func (analyzer *Analyzer) functionTypeShape(typeNode *shimast.Node) *shape {
	return analyzer.signatureShape(typeNode, typeNode)
}

// typeOperatorShape resolves readonly T[], readonly tuples and keyof. unique
// symbol is not checked structurally.
func (analyzer *Analyzer) typeOperatorShape(typeNode *shimast.Node) *shape {
	operator := typeNode.AsTypeOperatorNode()
	if isKeyof(typeNode) && !analyzer.isOpen(typeNode) {
		return analyzer.keysOf(typeNode, analyzer.shapeOf(operator.Type))
	}

	if operator.Operator != shimast.KindReadonlyKeyword {
		return analyzer.notStructural(typeNode)
	}

	inner := analyzer.shapeOf(operator.Type)
	if inner.kind != shapeArray && inner.kind != shapeTuple {
		return inner
	}

	return readonlyOf(inner, readonlyPrefix+inner.name)
}

const readonlyPrefix = "readonly "

// readonlyOf is a readonly copy of an array or tuple shape, named name.
func readonlyOf(inner *shape, name string) *shape {
	readonlyShape := *inner
	readonlyShape.readonly = true
	readonlyShape.name = name

	return &readonlyShape
}

func (analyzer *Analyzer) arrayTypeShape(typeNode *shimast.Node) *shape {
	return arrayShape(analyzer.shapeOf(typeNode.AsArrayTypeNode().ElementType))
}

// arrayShape is the shape of a mutable array of element.
func arrayShape(element *shape) *shape {
	name := element.name + "[]"
	if element.kind == shapeUnion || element.kind == shapeIntersection || element.kind == shapeFunction {
		name = settings.OpenParenthesis + element.name + ")[]"
	}

	return newShape(shapeArray, name, element)
}

// tupleShape resolves a tuple of fixed length. Tuples with optional or rest
// elements are not checked structurally.
func (analyzer *Analyzer) tupleShape(typeNode *shimast.Node) *shape {
	elements := typeNode.Elements()
	members := make([]*shape, settings.EmptyLength, len(elements))

	for _, element := range elements {
		elementType, fixed := fixedTupleElement(element)
		if !fixed {
			return analyzer.notStructural(typeNode)
		}

		members = append(members, analyzer.shapeOf(elementType))
	}

	return newShape(shapeTuple, nodeText(sourceFileOf(typeNode), typeNode), members...)
}

// fixedTupleElement returns the type of a tuple element, or false for an
// optional or rest element.
func fixedTupleElement(element *shimast.Node) (*shimast.Node, bool) {
	elementType := element
	if element.Kind == shimast.KindNamedTupleMember {
		if element.AsNamedTupleMember().DotDotDotToken != nil || element.QuestionToken() != nil {
			return nil, false
		}

		elementType = element.Type()
	}

	return elementType, elementType.Kind != shimast.KindOptionalType && elementType.Kind != shimast.KindRestType
}

func (analyzer *Analyzer) unionShape(typeNode *shimast.Node) *shape {
	return analyzer.combinedShape(shapeUnion, typeNode.AsUnionTypeNode().Types.Nodes, unionSeparator)
}

func (analyzer *Analyzer) intersectionShape(typeNode *shimast.Node) *shape {
	members := typeNode.AsIntersectionTypeNode().Types.Nodes

	return analyzer.combinedShape(shapeIntersection, members, intersectionSeparator)
}

// combinedShape resolves a union or an intersection. A union with a member
// that accepts anything accepts anything; an intersection leaves such a
// member out. A union of a type with a contract and one the plugin does not
// know cannot be checked: the value can be of either.
func (analyzer *Analyzer) combinedShape(kind shapeKind, typeNodes []*shimast.Node, separator string) *shape {
	members := make([]*shape, settings.EmptyLength, len(typeNodes))
	for _, typeNode := range typeNodes {
		members = append(members, analyzer.shapeOf(typeNode))
	}

	name := joinedNames(members, separator)

	if slices.ContainsFunc(members, func(member *shape) bool { return member.kind == shapeUnsupported }) {
		return newShape(shapeUnsupported, name)
	}

	if kind == shapeUnion {
		return analyzer.namedUnion(members, name)
	}

	if analyzer.narrowsThis(members) {
		return newShape(shapeUnsupported, name)
	}

	resolved := analyzer.withIndex(analyzer.intersectionOf(members), indexesOf(members))
	if resolved.kind == shapeIntersection && !isShared(resolved, members) {
		resolved.name = name
	}

	return resolved
}

// narrowsThis reports whether a member of an intersection has a field of the type this while
// another one has a condition: this is the whole intersection there, with that condition.
func (analyzer *Analyzer) narrowsThis(members []*shape) bool {
	return slices.ContainsFunc(members, func(member *shape) bool {
		return analyzer.hasFieldOfThis(member.declaration, map[*shimast.Node]bool{}) &&
			slices.ContainsFunc(members, func(other *shape) bool {
				return other != member && analyzer.mayHaveConditions(other)
			})
	})
}

// hasFieldOfThis reports whether an interface or a class, or one that it extends, has a field
// with this in its type.
func (analyzer *Analyzer) hasFieldOfThis(declaration *shimast.Node, seen map[*shimast.Node]bool) bool {
	if declaration == nil || seen[declaration] || !declaresObjectType(declaration) {
		return false
	}

	seen[declaration] = true

	return slices.ContainsFunc(declaredMembers(declaration), func(member *shimast.Node) bool {
		return (member.Kind == shimast.KindPropertySignature || member.Kind == shimast.KindPropertyDeclaration) &&
			analyzer.thisIn(member.Type()) != nil
	}) || slices.ContainsFunc(heritageOf(declaration), func(extended *shimast.Node) bool {
		return slices.ContainsFunc(analyzer.extendedDeclarations(extended), func(base *shimast.Node) bool {
			return analyzer.hasFieldOfThis(base, seen)
		})
	})
}

// indexesOf is the type of a value under a key of an intersection whose members
// the plugin cannot read, or nil when none of them has index signatures.
func indexesOf(members []*shape) *shape {
	var indexed []*shape

	for _, member := range members {
		if member.kind == shapeAnything && member.indexed != nil {
			indexed = append(indexed, member.indexed)
		}
	}

	switch len(indexed) {
	case settings.EmptyLength:
		return nil
	case singleMember:
		return indexed[elementMember]
	default:
		return newShape(shapeIntersection, joinedNames(indexed, intersectionSeparator), indexed...)
	}
}

// withIndex gives a shape the type of the values under its keys, in a copy: the
// shape can belong to a declaration. The copy is filled again when that shape is
// not complete: interface Tree { child?: Tree & Record<string, unknown> }.
func (analyzer *Analyzer) withIndex(current, indexed *shape) *shape {
	if indexed == nil {
		return current
	}

	copied := newShape(current.kind, current.name)

	analyzer.fillAfter(copied, []*shape{current}, func() {
		*copied = *current
		copied.indexed, copied.writableKeys = indexed, true
	})

	return copied
}

// namedUnion is the union of the members of a written union.
func (analyzer *Analyzer) namedUnion(members []*shape, name string) *shape {
	resolved := analyzer.unionOf(members)
	if (resolved.kind == shapeUnion || resolved.kind == shapeUnsupported) && !isShared(resolved, members) {
		resolved.name = name
	}

	return resolved
}

// isShared reports whether a combination of shapes is one that stands elsewhere
// too, as Size | never is Size: it keeps its name.
func isShared(resolved *shape, members []*shape) bool {
	return resolved.declaration != nil || slices.Contains(members, resolved)
}

// literalTypeShape resolves a string, number, boolean or null literal type.
func (analyzer *Analyzer) literalTypeShape(typeNode *shimast.Node) *shape {
	literal := typeNode.AsLiteralTypeNode().Literal

	switch literal.Kind {
	case shimast.KindStringLiteral, shimast.KindNoSubstitutionTemplateLiteral:
		return literalShape(javaScriptString(literal.Text()))
	case shimast.KindNumericLiteral:
		return numberLiteralShape(literal.Text(), "")
	case shimast.KindBigIntLiteral:
		return bigIntegerShape(literal.Text(), "")
	case shimast.KindTrueKeyword:
		return literalShape("true")
	case shimast.KindFalseKeyword:
		return literalShape("false")
	case shimast.KindNullKeyword:
		return literalShape("null")
	case shimast.KindPrefixUnaryExpression:
		return analyzer.negativeLiteralShape(typeNode, literal.AsPrefixUnaryExpression())
	default:
		return analyzer.notStructural(typeNode)
	}
}

// negativeLiteralShape resolves the literal types -5 and -5n.
func (analyzer *Analyzer) negativeLiteralShape(typeNode *shimast.Node, unary *shimast.PrefixUnaryExpression) *shape {
	switch {
	case unary.Operator != shimast.KindMinusToken:
		return analyzer.notStructural(typeNode)
	case unary.Operand.Kind == shimast.KindNumericLiteral:
		return numberLiteralShape(unary.Operand.Text(), "-")
	case unary.Operand.Kind == shimast.KindBigIntLiteral:
		return bigIntegerShape(unary.Operand.Text(), "-")
	default:
		return analyzer.notStructural(typeNode)
	}
}

// numberLiteralShape is the shape of a numeric literal type, written as the
// number it denotes.
func numberLiteralShape(text, sign string) *shape {
	number, parseError := parseNumericLiteral(text)
	if parseError != nil {
		return anythingShape()
	}

	encoded, encodeError := json.Marshal(number)
	if encodeError != nil {
		return anythingShape()
	}

	if number == settings.Zero {
		// The type -0 is the type 0.
		sign = ""
	}

	return literalShape(sign + string(encoded))
}

// bigIntegerShape is the shape of a literal type such as 0x10n, written as the number it denotes.
func bigIntegerShape(text, sign string) *shape {
	number, valid := new(big.Int).SetString(strings.TrimSuffix(text, bigIntegerSuffix), settings.EmptyLength)
	if !valid {
		return anythingShape()
	}

	if number.Sign() == settings.EmptyLength {
		sign = ""
	}

	return literalShape(sign + number.String() + bigIntegerSuffix)
}

const bigIntegerSuffix = "n"

// typeLiteralShape resolves an object type written in place: { sku: NonEmptyString }.
func (analyzer *Analyzer) typeLiteralShape(typeNode *shimast.Node) *shape {
	if len(typeNode.Members()) == settings.EmptyLength {
		return newShape(shapeNonNullish, "{}")
	}

	resolved := newShape(shapeObject, nodeText(sourceFileOf(typeNode), typeNode))
	resolved.fields = analyzer.withOverloads(analyzer.memberFields(typeNode.Members()))
	resolved.open = analyzer.hasHiddenMember(typeNode.Members())
	resolved.setters = analyzer.askingSetters(resolved, typeNode.Members())
	analyzer.addIndexes(resolved, typeNode.Members())

	return resolved
}

// referenceShape resolves a reference to a type alias, an interface or a
// class of the project, to a type parameter, or to a type of the standard
// library.
func (analyzer *Analyzer) referenceShape(typeNode *shimast.Node) *shape {
	name := referencedName(typeNode)
	if name == nil {
		return analyzer.inferredTypeShape(typeNode)
	}

	if isImportedValue(typeNode) {
		return analyzer.valueTypeShape(typeNode)
	}

	if class := analyzer.extendedClass(typeNode, name); class != nil {
		return analyzer.writtenShape(typeNode, analyzer.symbolOfClass(class), class)
	}

	symbol := resolveTypeSymbol(analyzer.checker, name)
	if symbol == nil || len(symbol.Declarations()) == settings.EmptyLength {
		return analyzer.notStructural(typeNode)
	}

	declaration := declarationOfType(symbol)

	switch {
	case symbol.Flags()&shimast.SymbolFlagsTypeParameter != noFlags:
		return analyzer.shapeOfParameter(symbol)
	case isStandardLibraryFile(sourceFileOf(declaration)):
		return analyzer.standardLibraryShape(typeNode, symbol, declaration)
	default:
		return analyzer.writtenShape(typeNode, symbol, declaration)
	}
}

// extendedClass is the class that the extends of a class or an interface names, or nil.
func (analyzer *Analyzer) extendedClass(typeNode, name *shimast.Node) *shimast.Node {
	if typeNode.Kind != shimast.KindExpressionWithTypeArguments {
		return nil
	}

	class := analyzer.classNamed(name)
	if class == nil || class.Symbol() == nil {
		return nil
	}

	return class
}

// isImportedValue reports whether a type is typeof import("...").value.
func isImportedValue(typeNode *shimast.Node) bool {
	return typeNode.Kind == shimast.KindImportType && typeNode.AsImportTypeNode().IsTypeOf
}

// declarationOfType is the first declaration of a symbol that makes a type: a
// constant can have the same name and stand before it.
func declarationOfType(symbol *shimast.Symbol) *shimast.Node {
	declarations := symbol.Declarations()

	return declarations[max(settings.FirstElement, slices.IndexFunc(declarations, isNamedType))]
}

// isNamedType reports whether a declaration makes a type with a structure.
func isNamedType(declaration *shimast.Node) bool {
	return isTypeAlias(declaration) || declaration.Kind == shimast.KindInterfaceDeclaration ||
		declaration.Kind == shimast.KindEnumDeclaration || isClassLike(declaration)
}

// writtenShape resolves a reference to a type that is not one of the standard
// library.
func (analyzer *Analyzer) writtenShape(
	typeNode *shimast.Node,
	symbol *shimast.Symbol,
	declaration *shimast.Node,
) *shape {
	switch {
	case declaration.Kind == shimast.KindEnumDeclaration:
		return analyzer.enumShape(symbol, declaration)
	case declaration.Kind == shimast.KindEnumMember:
		return analyzer.enumMemberShape(declaration)
	case !analyzer.projectFiles.has(sourceFileOf(declaration)):
		return analyzer.packagedShape(typeNode, symbol, declaration)
	case !isNamedType(declaration):
		return analyzer.inferredTypeShape(typeNode)
	case len(declaration.TypeParameters()) > settings.EmptyLength:
		return analyzer.usedShape(typeNode, symbol, declaration)
	default:
		return analyzer.declaredShape(symbol, declaration)
	}
}

// declaredShape resolves a type alias, interface or class of the project,
// once: a type that refers to itself gets the same shape.
func (analyzer *Analyzer) declaredShape(symbol *shimast.Symbol, declaration *shimast.Node) *shape {
	if known, found := analyzer.declaredShapes[declaration]; found {
		return known
	}

	resolved := newShape(shapeObject, nameOfDeclared(symbol, declaration))
	resolved.declaration = declaration
	analyzer.declaredShapes[declaration] = resolved

	return analyzer.whole(func() *shape {
		analyzer.within(nil, func() { analyzer.fillDeclared(resolved, symbol, declaration) })

		return resolved
	})
}

// fillDeclared fills the shape of a declaration.
func (analyzer *Analyzer) fillDeclared(resolved *shape, symbol *shimast.Symbol, declaration *shimast.Node) {
	analyzer.incomplete[resolved] = true

	if isTypeAlias(declaration) {
		analyzer.aliasShape(resolved, declaration)

		return
	}

	analyzer.fillFields(resolved, symbol.Declarations())
}

// aliasShape fills the shape of a type alias with the shape of its body,
// keeping the alias name.
func (analyzer *Analyzer) aliasShape(resolved *shape, declaration *shimast.Node) {
	var body *shape
	if declaration.Type().Kind == shimast.KindIntrinsicKeyword {
		body = analyzer.intrinsicShape(declaration.Type(), declaration)
	} else {
		body = analyzer.shapeOf(declaration.Type())
	}

	analyzer.fillAfter(resolved, []*shape{body}, func() {
		name, use := resolved.name, resolved.use
		*resolved = *body

		if body.use == nil {
			resolved.use = use
		}

		switch body.kind {
		case shapeScalar, shapeAnything, shapeNever, shapeNonNullish:
		default:
			resolved.name = name
			resolved.declaration = declarationUnder(declaration, body)
		}
	})
}

// declarationUnder is the declaration of a type under an alias: the alias, or the enum that
// it names, because the check of an enum with one member asks for the enum.
func declarationUnder(alias *shimast.Node, body *shape) *shimast.Node {
	if body.declaration != nil && body.declaration.Kind == shimast.KindEnumDeclaration {
		return body.declaration
	}

	return alias
}

// standardLibraryShape resolves Array, ReadonlyArray, Map, ReadonlyMap, Set
// and ReadonlySet, and the generic type aliases, such as Partial. Every other
// type of the standard library is not checked structurally.
func (analyzer *Analyzer) standardLibraryShape(
	typeNode *shimast.Node,
	symbol *shimast.Symbol,
	declaration *shimast.Node,
) *shape {
	if symbol.Name() == awaitedTypeName && len(typeNode.TypeArguments()) == singleMember {
		return analyzer.awaitedReference(typeNode)
	}

	if isTypeAlias(declaration) &&
		len(declaration.TypeParameters()) > settings.EmptyLength {
		return analyzer.withRecordIndex(typeNode, symbol, analyzer.usedShape(typeNode, symbol, declaration))
	}

	return analyzer.collectionShape(typeNode, symbol.Name())
}

// awaitedReference resolves Awaited<Type>.
func (analyzer *Analyzer) awaitedReference(typeNode *shimast.Node) *shape {
	awaiting := typeNode.TypeArguments()[elementMember]
	awaited, known := analyzer.awaitedAnnotation(awaiting)

	switch {
	case analyzer.isOpen(awaiting):
		return analyzer.notStructural(typeNode)
	case known:
		return awaited
	default:
		return newShape(shapeUnsupported, nodeText(sourceFileOf(typeNode), typeNode))
	}
}

// awaitedAnnotation is awaitedShape for a written type. A union is taken apart here: as
// one shape it does not say what its Promise resolves to.
func (analyzer *Analyzer) awaitedAnnotation(typeNode *shimast.Node) (*shape, bool) {
	switch typeNode.Kind {
	case shimast.KindParenthesizedType:
		return analyzer.awaitedAnnotation(typeNode.AsParenthesizedTypeNode().Type)
	case shimast.KindUnionType:
		members := typeNode.AsUnionTypeNode().Types.Nodes
		awaited := make([]*shape, settings.EmptyLength, len(members))

		for _, member := range members {
			resolved, known := analyzer.awaitedAnnotation(member)
			if !known {
				return nil, false
			}

			awaited = append(awaited, resolved)
		}

		return analyzer.unionOf(awaited), true
	default:
		return analyzer.awaitedShape(analyzer.shapeOf(typeNode))
	}
}

// collectionShape resolves the types of the standard library that are no alias.
func (analyzer *Analyzer) collectionShape(typeNode *shimast.Node, name string) *shape {
	if resolved, found := classOfLibraryShape(name); found {
		return resolved
	}

	arguments := typeNode.TypeArguments()
	members := make([]*shape, settings.EmptyLength, len(arguments))

	for _, argument := range arguments {
		members = append(members, analyzer.shapeOf(argument))
	}

	build, found := standardLibraryShapes()[name]
	if !found || len(members) != build.arguments {
		return analyzer.unlistedShape(typeNode, name, members)
	}

	return build.shape(nodeText(sourceFileOf(typeNode), typeNode), members)
}

// unlistedShape is the shape of a type of the library whose contents no check can list.
func (analyzer *Analyzer) unlistedShape(typeNode *shimast.Node, name string, members []*shape) *shape {
	resolved := analyzer.outsideShape(typeNode)

	switch isGeneric := len(members) > settings.EmptyLength; {
	case analyzer.promisedType(typeNode) != nil, isGeneric && name == promiseLikeName:
		resolved.promised = members[elementMember]
	case isGeneric && (isReadAsList(name) || givesElements(name)):
		resolved.walked = members[elementMember]
	default:
	}

	if name == weakMapTypeName || name == weakSetTypeName {
		resolved.weak = members
	}

	return resolved
}

// withRecordIndex gives a Record whose keys are not all known the type of the
// values under them, in a copy: the shape can stand elsewhere too.
func (analyzer *Analyzer) withRecordIndex(typeNode *shimast.Node, symbol *shimast.Symbol, used *shape) *shape {
	if symbol.Name() != recordTypeName || len(typeNode.TypeArguments()) != mapMembers {
		return used
	}

	if !analyzer.isIncomplete(used) && used.kind == shapeObject {
		return used
	}

	indexed := analyzer.shapeOf(typeNode.TypeArguments()[valueMember])
	resolved := newShape(shapeObject, used.name)

	analyzer.fillAfter(resolved, []*shape{used}, func() {
		*resolved = *used

		if used.kind != shapeObject {
			resolved.indexed, resolved.writableKeys = indexed, true
		}
	})

	return resolved
}

// standardLibraryBuilder builds the shape of a generic type of the standard
// library from the shapes of its type arguments.
type standardLibraryBuilder struct {
	shape     func(text string, members []*shape) *shape
	arguments int
}

// standardLibraryShapes are the generic types of the standard library that
// are checked structurally.
func standardLibraryShapes() map[string]standardLibraryBuilder {
	array := standardLibraryBuilder{arguments: singleMember, shape: func(text string, members []*shape) *shape {
		resolved := arrayShape(members[elementMember])
		resolved.name = text

		return resolved
	}}
	readonlyArray := standardLibraryBuilder{arguments: singleMember, shape: func(text string, members []*shape) *shape {
		return readonlyOf(arrayShape(members[elementMember]), text)
	}}
	mapShape := standardLibraryBuilder{arguments: mapMembers, shape: func(text string, members []*shape) *shape {
		return newShape(shapeMap, text, members...)
	}}
	setShape := standardLibraryBuilder{arguments: singleMember, shape: func(text string, members []*shape) *shape {
		return newShape(shapeSet, text, members...)
	}}

	return map[string]standardLibraryBuilder{
		arrayTypeName: array, readonlyArrayTypeName: readonlyArray,
		mapTypeName: mapShape, readonlyMapTypeName: mapShape,
		setTypeName: setShape, readonlySetTypeName: setShape,
	}
}

// fillFields fills the shape of an interface or class of the project with the
// fields of all its declarations, with those of the types it extends first. A
// field declared again replaces the inherited one.
func (analyzer *Analyzer) fillFields(resolved *shape, declarations []*shimast.Node) {
	bases := make([]*shape, settings.EmptyLength, len(declarations))

	for _, declaration := range declarations {
		for _, base := range heritageOf(declaration) {
			bases = append(bases, analyzer.shapeOf(base))
		}
	}

	analyzer.fillAfter(resolved, bases, func() {
		for _, base := range bases {
			analyzer.extend(resolved, base)
			resolved.inheritIndexes(base)
		}

		for _, declaration := range declarations {
			resolved.fields = replaceFields(resolved.fields, analyzer.inheritedWithThis(resolved, declaration))
		}

		analyzer.addMembers(resolved, declarations)
	})
}

// addMembers adds the fields that the declarations of an interface or class
// have themselves.
func (analyzer *Analyzer) addMembers(resolved *shape, declarations []*shimast.Node) {
	own := make([]*field, settings.EmptyLength, len(declarations))

	withMembers := slices.DeleteFunc(slices.Clone(declarations), func(declaration *shimast.Node) bool {
		return declaration.Kind != shimast.KindInterfaceDeclaration && !isClassLike(declaration)
	})

	for _, declaration := range withMembers {
		own = append(own, analyzer.memberFields(declaration.Members())...)
		own = append(own, analyzer.assignedFields(declaration)...)
		resolved.open = resolved.open || analyzer.hasHiddenMember(declaration.Members())
		analyzer.addIndexes(resolved, declaration.Members())
	}

	resolved.fields = replaceFields(resolved.fields, analyzer.withOverloads(own))

	for _, declaration := range withMembers {
		resolved.setters = replaceFields(resolved.setters, analyzer.askingSetters(resolved, declaration.Members()))
	}
}

// withOverloads makes one field of the overloads of a method. Which of them a
// type such as ReturnType uses depends on their order, so the shape names no
// signature, and has the function of each of them as a member.
func (analyzer *Analyzer) withOverloads(fields []*field) []*field {
	var merged []*field

	for _, next := range fields {
		earlier := fieldNamed(merged, next.name)
		if earlier == nil || earlier.shape.kind != shapeFunction || next.shape.kind != shapeFunction {
			merged = analyzer.joinFields(merged, []*field{next})

			continue
		}

		overloaded := *next
		overloaded.shape = newShape(shapeFunction, next.name, slices.Concat(overloadsOf(earlier), overloadsOf(next))...)
		merged = replaceFields(merged, []*field{&overloaded})
	}

	return merged
}

func overloadsOf(method *field) []*shape {
	if method.shape.signature == nil {
		return method.shape.members
	}

	return []*shape{method.shape}
}

// extend adds the fields of a type that an interface or class extends. When
// they are not known, the type is one the plugin cannot check, if a contract is
// in it.
func (analyzer *Analyzer) extend(resolved, base *shape) {
	fields, known := analyzer.objectFields(base)
	if base.kind == shapeObject {
		fields, known = base.fields, !base.open
	}

	resolved.fields = analyzer.joinFields(resolved.fields, fields)
	resolved.open = resolved.open || !known
	resolved.setters = replaceFields(resolved.setters, base.setters)

	if !known && base.kind != shapeObject && analyzer.mayHaveConditions(base) {
		resolved.fields = append(resolved.fields, unsupportedField(base.name))
	}
}

// joinFields adds fields of a type that has the earlier ones too, as two extended interfaces and
// two declarations of one interface give them: a value has to satisfy both types of a field. For
// TypeScript they are one type, so it does not report that their conditions differ.
func (analyzer *Analyzer) joinFields(fields, added []*field) []*field {
	for _, next := range added {
		earlier := fieldNamed(fields, next.name)
		if earlier == nil || earlier.shape.kind == shapeFunction {
			fields = replaceFields(fields, []*field{next})

			continue
		}

		fields = replaceFields(fields, []*field{analyzer.joinedField(earlier, next)})
	}

	return fields
}

// joinedField is a field that satisfies the types of two others of its name.
func (analyzer *Analyzer) joinedField(earlier, next *field) *field {
	joined := *next
	joined.computed = analyzer.areChecked(earlier, next)

	if analyzer.identityOf(earlier.shape) != analyzer.identityOf(next.shape) {
		joined.shape = analyzer.listOfBoth(earlier.shape, next.shape)
		joined.optional = earlier.optional && next.optional
		joined.readonly = earlier.readonly && next.readonly
	}

	return &joined
}

// unsupportedField stands for a part of an object type the plugin cannot check.
func unsupportedField(name string) *field {
	return &field{
		name: name, shape: newShape(shapeUnsupported, name), optional: false, readonly: true, private: true,
		numeric: false, method: false, computed: false, inferred: false,
	}
}

// addIndexes gives an object the types of the values that the index signatures
// among the members of an object type state.
func (analyzer *Analyzer) addIndexes(resolved *shape, members []*shimast.Node) {
	for _, member := range members {
		if member.Kind == shimast.KindIndexSignature && analyzer.isUnnamed(member) {
			analyzer.addIndex(resolved, member)
		}
	}

	if resolved.indexed == nil || resolved.partlyIndexed {
		resolved.indexed = analyzer.oneOf(resolved.underSignatures())
		resolved.partlyIndexed = resolved.indexed != nil
	}
}

func (analyzer *Analyzer) addIndex(resolved *shape, signature *shimast.Node) {
	resolved.writableKeys = resolved.writableKeys || !isReadonlyMember(signature)

	key := signature.Parameters()[settings.FirstElement].Type()
	if key.Kind == shimast.KindStringKeyword {
		resolved.indexed, resolved.partlyIndexed = analyzer.shapeOf(signature.Type()), false
	} else {
		resolved.signatures = append(resolved.signatures,
			&signatureShape{key: key, shape: analyzer.shapeOf(signature.Type())})
	}
}

// hasSetter reports whether a member can be written through a setter.
func hasSetter(member *shimast.Node) bool {
	return slices.ContainsFunc(member.Symbol().Declarations(), func(other *shimast.Node) bool {
		return other.Kind == shimast.KindSetAccessor
	})
}

func isReadonlyMember(member *shimast.Node) bool {
	return member.ModifierFlags()&shimast.ModifierFlagsReadonly != noFlags
}

// underSignatures are the types of a value under a key that is not known, when no
// signature is for every name: that of one of the others.
func (current *shape) underSignatures() []*shape {
	values := make([]*shape, settings.EmptyLength, len(current.signatures))

	for _, signature := range current.signatures {
		if !slices.Contains(values, signature.shape) {
			values = append(values, signature.shape)
		}
	}

	return values
}

// inheritIndexes gives an object the index signatures of a type that it
// extends. A signature of its own replaces them.
func (current *shape) inheritIndexes(base *shape) {
	current.writableKeys = current.writableKeys || base.writableKeys
	current.signatures = append(current.signatures, base.signatures...)

	if current.indexed == nil && !base.partlyIndexed {
		current.indexed = base.indexed
	}
}

// replaceFields appends added to fields; a field of the same name replaces
// the earlier one in its place.
func replaceFields(fields, added []*field) []*field {
	for _, next := range added {
		index := slices.IndexFunc(fields, func(earlier *field) bool { return earlier.name == next.name })
		if index == notFound {
			fields = append(fields, next)
		} else {
			fields[index] = next
		}
	}

	return fields
}

// heritageOf returns the types an interface or class extends.
func heritageOf(declaration *shimast.Node) []*shimast.Node {
	var clauses *shimast.NodeList

	switch {
	case declaration.Kind == shimast.KindInterfaceDeclaration:
		clauses = declaration.AsInterfaceDeclaration().HeritageClauses
	case isClassLike(declaration):
		clauses = declaration.ClassLikeData().HeritageClauses
	default:
	}

	if clauses == nil {
		return nil
	}

	return extendedTypes(clauses.Nodes)
}

// extendedTypes returns the types of the extends clauses.
func extendedTypes(clauses []*shimast.Node) []*shimast.Node {
	var extended []*shimast.Node

	for _, clause := range clauses {
		if clause.AsHeritageClause().Token == shimast.KindExtendsKeyword {
			extended = append(extended, clause.AsHeritageClause().Types.Nodes...)
		}
	}

	return extended
}

// memberFields returns the fields of the members of an object type,
// interface or class: properties with their declared types, methods as
// functions, the get accessors, and the parameter properties of a constructor.
// Static members, private names, names that are computed from something else
// than a literal, and index signatures are not fields.
func (analyzer *Analyzer) memberFields(members []*shimast.Node) []*field {
	var fields []*field

	for _, member := range members {
		switch {
		case member.Kind == shimast.KindConstructor:
			fields = append(fields, analyzer.parameterPropertyFields(member)...)
		case analyzer.hidesContract(member):
			fields = append(fields, unsupportedField(nodeText(sourceFileOf(member), member)))
		default:
			if memberField, isField := analyzer.memberField(member); isField {
				fields = append(fields, memberField)
			}
		}
	}

	return fields
}

// hidesContract reports whether a member that makes no field has a condition. The signature of a
// function is compared as a function type is (calledAs).
func (analyzer *Analyzer) hidesContract(member *shimast.Node) bool {
	if isCalledSignature(member) {
		return false
	}

	return (analyzer.isUnread(member) || analyzer.isConcealed(member)) && analyzer.containsContract(member) ||
		analyzer.isInferredField(member)
}

func isCalledSignature(member *shimast.Node) bool {
	return member.Kind == shimast.KindCallSignature || member.Kind == shimast.KindConstructSignature
}

// isConcealed reports whether a field of a generic class holds what a type argument stands for
// without showing it: a private field, which no other file sees, or one without an annotation.
// Nothing would compare it when new Box(-1) becomes a Box<PositiveNumber>. A function
// holds nothing of its own.
func (analyzer *Analyzer) isConcealed(member *shimast.Node) bool {
	if member.Kind != shimast.KindPropertyDeclaration || !analyzer.isScoped(member) {
		return false
	}

	return member.Type() != nil && member.Name().Kind == shimast.KindPrivateIdentifier ||
		member.Type() == nil && member.Initializer() != nil && !isFunctionExpression(member.Initializer())
}

// isUnread reports whether a member is no field that the plugin reads: it has no
// name, or it is the set without a get of an object type or an interface. A
// setter of a class checks what it takes itself.
func (analyzer *Analyzer) isUnread(member *shimast.Node) bool {
	name, _ := analyzer.fieldName(member)

	return analyzer.isUnnamed(member) || member.Kind == shimast.KindSetAccessor && !isClassLike(member.Parent) &&
		!slices.ContainsFunc(member.Parent.Members(), func(other *shimast.Node) bool {
			read, named := analyzer.fieldName(other)

			return named && other.Kind == shimast.KindGetAccessor && read == name
		})
}

// isUnnamed reports whether a member is an index, call or construct signature
// or has a name that is no text, such as a symbol: not a field, and not
// checked. A static one is no member of an instance.
func (analyzer *Analyzer) isUnnamed(member *shimast.Node) bool {
	if member.ModifierFlags()&shimast.ModifierFlagsStatic != noFlags {
		return false
	}

	switch member.Kind {
	case shimast.KindIndexSignature, shimast.KindCallSignature, shimast.KindConstructSignature:
		return true
	case shimast.KindPropertySignature, shimast.KindPropertyDeclaration, shimast.KindGetAccessor,
		shimast.KindMethodSignature, shimast.KindMethodDeclaration:
		_, named := analyzer.fieldName(member)

		return !named && member.Name().Kind == shimast.KindComputedPropertyName
	default:
		return false
	}
}

// hasHiddenMember reports whether an object type has a member that is none of
// its fields: one without a name, one whose name begins with #, or a set, which
// is checked where it is declared.
func (analyzer *Analyzer) hasHiddenMember(members []*shimast.Node) bool {
	return slices.ContainsFunc(members, func(member *shimast.Node) bool {
		if member.ModifierFlags()&shimast.ModifierFlagsStatic != noFlags {
			return false
		}

		return analyzer.isUnnamed(member) || member.Kind == shimast.KindSetAccessor ||
			member.Name() != nil && member.Name().Kind == shimast.KindPrivateIdentifier
	})
}

// memberField is the field a property or method declares, or false for a
// static member, a private or computed name, or any other member.
func (analyzer *Analyzer) memberField(member *shimast.Node) (*field, bool) {
	name, named := analyzer.fieldName(member)
	if !named || member.ModifierFlags()&shimast.ModifierFlagsStatic != noFlags {
		return nil, false
	}

	memberShape, isField := analyzer.memberShape(member, name)
	if !isField {
		return nil, false
	}

	return &field{
		name:     name,
		shape:    memberShape,
		optional: member.QuestionToken() != nil,
		readonly: isReadonlyMember(member) || member.Kind == shimast.KindGetAccessor && !hasSetter(member),
		private:  isPrivate(member),
		numeric:  isNumericName(member.Name()),
		method:   member.Kind == shimast.KindMethodSignature || member.Kind == shimast.KindMethodDeclaration,
		computed: member.Kind == shimast.KindGetAccessor && isClassLike(member.Parent),
		inferred: isFieldWithoutType(member),
	}, true
}

// isNumericName reports whether a member has a number as its name, 5 or [5].
func isNumericName(name *shimast.Node) bool {
	if name.Kind == shimast.KindComputedPropertyName {
		name = name.Expression()
	}

	return name.Kind == shimast.KindNumericLiteral
}

// memberShape returns the shape of a property or method, or false for any
// other member.
func (analyzer *Analyzer) memberShape(member *shimast.Node, name string) (*shape, bool) {
	switch member.Kind {
	case shimast.KindPropertySignature, shimast.KindPropertyDeclaration:
		return analyzer.propertyShape(member, name), true
	case shimast.KindGetAccessor:
		return analyzer.accessorShape(member, name), true
	case shimast.KindMethodSignature, shimast.KindMethodDeclaration:
		return analyzer.methodShape(member, name), true
	default:
		return nil, false
	}
}

// propertyShape is the shape of a property. The type of a function that is
// written as the value of the property says what the property takes and returns.
func (analyzer *Analyzer) propertyShape(member *shimast.Node, name string) *shape {
	switch {
	case member.Type() != nil:
		return analyzer.shapeOf(member.Type())
	case member.Initializer() != nil && isFunctionExpression(member.Initializer()):
		return analyzer.methodShape(member.Initializer(), name)
	default:
		return analyzer.storedShape(analyzer.checker.GetTypeAtLocation(member), member.Initializer(), name)
	}
}

func (analyzer *Analyzer) methodShape(signature *shimast.Node, name string) *shape {
	resolved := analyzer.signatureShape(signature, signature)
	resolved.name = name

	return resolved
}

// accessorShape is the shape of a property that is declared with get. When its
// set takes another type than the get gives, no shape is that of the property. A
// write into it is found by the declaration of the set, but not when that names a
// type parameter: such a set cannot be checked when it can have a condition.
func (analyzer *Analyzer) accessorShape(getter *shimast.Node, name string) *shape {
	given := getter.Type()
	taken := analyzer.setterAnnotation(getter, name)

	switch {
	case given == nil && taken == nil:
		return unresolvedShape()
	case given == nil:
		// The get has the type of the set, as in the checker.
		return analyzer.shapeOf(taken)
	case taken == nil || isWrittenAlike(given, taken) ||
		analyzer.identityOf(analyzer.shapeOf(given)) == analyzer.identityOf(analyzer.shapeOf(taken)):
		return analyzer.shapeOf(given)
	case analyzer.isScoped(taken) && analyzer.mayHaveConditions(analyzer.shapeOf(taken)):
		return newShape(shapeUnsupported, nodeText(sourceFileOf(taken), taken))
	default:
		return analyzer.shapeOf(given)
	}
}

// membersOf are the members of a class, an interface or an object literal.
func membersOf(declaration *shimast.Node) []*shimast.Node {
	if declaration.Kind == shimast.KindObjectLiteralExpression {
		return declaration.Properties()
	}

	return declaration.Members()
}

// setterAnnotation is the type that the set beside a get takes, or nil.
func (analyzer *Analyzer) setterAnnotation(getter *shimast.Node, name string) *shimast.Node {
	for _, member := range membersOf(getter.Parent) {
		if setterName, _ := analyzer.fieldName(member); member.Kind == shimast.KindSetAccessor && setterName == name {
			return writtenAnnotation(member)
		}
	}

	return nil
}

// isWrittenAlike reports whether two types of one declaration are written with
// the same words. The names in them mean the same there, so the types are equal.
func isWrittenAlike(first, second *shimast.Node) bool {
	return first.Kind == second.Kind && slices.Equal(wordsOf(first), wordsOf(second))
}

// wordsOf are the texts of the parts of a type that have no parts themselves, and
// what stands between them, without the white space there.
func wordsOf(typeNode *shimast.Node) []string {
	const separators = " \t\r\n;,"

	var words []string

	text := sourceFileOf(typeNode).Text()
	position := skipTrivia(text, typeNode.Pos())
	addBetween := func(end int) {
		if between := strings.Trim(text[position:end], separators); between != "" {
			words = append(words, between)
		}
	}

	typeNode.ForEachChild(func(part *shimast.Node) bool {
		addBetween(skipTrivia(text, part.Pos()))
		words = append(words, wordsOf(part)...)
		position = part.End()

		return false
	})
	addBetween(typeNode.End())

	return words
}

func isPrivate(member *shimast.Node) bool {
	return member.ModifierFlags()&(shimast.ModifierFlagsPrivate|shimast.ModifierFlagsProtected) != noFlags
}

// parameterPropertyFields returns the fields a constructor declares with
// parameter properties (constructor(readonly price: PositiveOrZeroNumber)).
func (analyzer *Analyzer) parameterPropertyFields(constructor *shimast.Node) []*field {
	var fields []*field

	for _, parameter := range constructor.Parameters() {
		flags := parameter.ModifierFlags()
		if flags&shimast.ModifierFlagsParameterPropertyModifier == noFlags ||
			parameter.Name().Kind != shimast.KindIdentifier {
			continue
		}

		fields = append(fields, &field{
			name:     parameter.Name().Text(),
			shape:    analyzer.shapeOf(parameter.Type()),
			optional: parameter.QuestionToken() != nil,
			readonly: flags&shimast.ModifierFlagsReadonly != noFlags,
			private:  isPrivate(parameter),
			numeric:  false,
			method:   false,
			computed: false, inferred: false,
		})
	}

	return fields
}

// fieldName returns the name of a member written as an identifier, a string literal, a
// numeric literal, or a constant in brackets.
func (analyzer *Analyzer) fieldName(member *shimast.Node) (string, bool) {
	name := member.Name()
	if name == nil {
		return "", false
	}

	return analyzer.propertyName(name)
}
