package analyze

import (
	"encoding/json"
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// shapeKind is what a declared type asks of a value at runtime and in proofs.
type shapeKind int

// The kinds of shapes. shapeAnything has no check: any, unknown, type
// parameters, and types declared outside the project. shapeUnsupported is a
// type that mentions a library contract where the plugin cannot check it
// (Promise<PositiveOrZeroNumber>, a generic type of the project): the obligations of
// such a value are CP200.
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
	// reference is a generic type with its type arguments whose structure is not read:
	// Promise<Item>, Box<Item>.
	reference *shimast.Node
	// written is the annotation of a type whose structure is not read, or of an object type
	// without a name.
	written *shimast.Node
	// name is the type as messages show it: Item, readonly Item[], Item | undefined.
	name string
	// literal is the JavaScript text of a literal type ("open", 1, true, null,
	// undefined), or the typeof name of a shapeTypeof (bigint, symbol).
	literal string
	// fields are the fields of an object, in declaration order.
	fields []*field
	// members are the members of a union or intersection, the elements of a
	// tuple, the element of an array or Set, or the key and value of a Map.
	members []*shape
	kind    shapeKind
	// readonly marks readonly T[], ReadonlyArray<T> and readonly tuples.
	readonly bool
	// outside marks a class declared outside the project (outsideClass), whose
	// structure is not read.
	outside bool
	// fixed marks a type whose structure is not read, and that TypeScript shows
	// as readonly all the way down (readonlyThroughout).
	fixed bool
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
	// method marks a method: no declaration can make it readonly.
	method bool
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
		literal: "",
		fields:  nil, indexed: nil, signatures: nil, partlyIndexed: false, writableKeys: false,
		readonly: false, outside: false, fixed: false,
	}
}

// element is the element shape of an array or Set.
func (current *shape) element() *shape { return current.members[elementMember] }

// shapeOf resolves a type annotation to its shape.
func (analyzer *Analyzer) shapeOf(typeNode *shimast.Node) *shape {
	if typeNode == nil {
		return anythingShape()
	}

	if known, found := analyzer.shapes[typeNode]; found {
		return known
	}

	resolved := analyzer.resolveShape(typeNode)
	if resolved.kind == shapeAnything || resolved.kind == shapeUnsupported {
		resolved.fixed = analyzer.readonlyThroughout(analyzer.checker.GetTypeAtLocation(typeNode))
	}

	if resolved.written == nil && needsAnnotation(resolved) {
		resolved.written = typeNode
	}

	analyzer.shapes[typeNode] = resolved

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
	typeofShape := func(name string) func(*shimast.Node) *shape {
		return func(*shimast.Node) *shape {
			resolved := newShape(shapeTypeof, name)
			resolved.literal = name

			return resolved
		}
	}
	undefinedShape := func(*shimast.Node) *shape { return literalShape("undefined") }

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
		shimast.KindVoidKeyword:      undefinedShape,
		shimast.KindNullKeyword:      func(*shimast.Node) *shape { return literalShape("null") },
		shimast.KindBigIntKeyword:    typeofShape("bigint"),
		shimast.KindSymbolKeyword:    typeofShape("symbol"),
		shimast.KindObjectKeyword:    func(*shimast.Node) *shape { return newShape(shapeNonPrimitive, "object") },
		shimast.KindFunctionType:     functionShape,
		shimast.KindConstructorType:  functionShape,
		shimast.KindTypeLiteral:      analyzer.typeLiteralShape,
		shimast.KindTypeReference:    analyzer.referenceShape,
		shimast.KindAnyKeyword:       func(*shimast.Node) *shape { return anythingShape() },
		shimast.KindUnknownKeyword:   func(*shimast.Node) *shape { return anythingShape() },
		shimast.KindNeverKeyword:     func(*shimast.Node) *shape { return anythingShape() },
		shimast.KindThisType:         analyzer.notStructural,
		shimast.KindExpressionWithTypeArguments: func(typeNode *shimast.Node) *shape {
			return analyzer.notStructural(typeNode)
		},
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

func literalShape(text string) *shape {
	resolved := newShape(shapeLiteral, text)
	resolved.literal = text

	return resolved
}

// notStructural is the shape of a type the plugin does not check
// structurally: nothing to check, or CP200 when a library contract is in it.
func (analyzer *Analyzer) notStructural(typeNode *shimast.Node) *shape {
	resolved := anythingShape()
	if analyzer.containsContract(typeNode) {
		resolved = newShape(shapeUnsupported, nodeText(sourceFileOf(typeNode), typeNode))
	}

	if typeNode.Kind == shimast.KindTypeReference && len(typeNode.TypeArguments()) > settings.EmptyLength {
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

func functionShape(typeNode *shimast.Node) *shape {
	return newShape(shapeFunction, nodeText(sourceFileOf(typeNode), typeNode))
}

// typeOperatorShape resolves readonly T[] and readonly tuples. keyof and
// unique symbol are not checked structurally.
func (analyzer *Analyzer) typeOperatorShape(typeNode *shimast.Node) *shape {
	operator := typeNode.AsTypeOperatorNode()
	if operator.Operator != shimast.KindReadonlyKeyword {
		return analyzer.notStructural(typeNode)
	}

	inner := analyzer.shapeOf(operator.Type)
	if inner.kind != shapeArray && inner.kind != shapeTuple {
		return inner
	}

	return readonlyOf(inner, "readonly "+inner.name)
}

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
	return analyzer.combinedShape(
		shapeIntersection, typeNode.AsIntersectionTypeNode().Types.Nodes, intersectionSeparator)
}

// combinedShape resolves a union or an intersection. A union with a member
// that accepts anything accepts anything; an intersection leaves such a
// member out, but keeps the type of the values under its keys.
func (analyzer *Analyzer) combinedShape(kind shapeKind, typeNodes []*shimast.Node, separator string) *shape {
	members := make([]*shape, settings.EmptyLength, len(typeNodes))
	names := make([]string, settings.EmptyLength, len(typeNodes))

	var indexed []*shape

	for _, typeNode := range typeNodes {
		member := analyzer.shapeOf(typeNode)
		names = append(names, member.name)

		switch {
		case member.kind == shapeUnsupported:
			return newShape(shapeUnsupported, strings.Join(names, separator))
		case member.kind != shapeAnything:
			members = append(members, member)
		case kind == shapeUnion:
			return anythingShape()
		case member.indexed != nil:
			indexed = append(indexed, member.indexed)
		default:
		}
	}

	return analyzer.withIndex(joinedShape(kind, strings.Join(names, separator), members), allShapes(indexed))
}

// allShapes is the type of a value that has to satisfy several types, or nil
// when there is none.
func allShapes(members []*shape) *shape {
	if len(members) == settings.EmptyLength {
		return nil
	}

	return joinedShape(shapeIntersection, joinedNames(members, intersectionSeparator), members)
}

// joinedNames is the name of a type made of several.
func joinedNames(members []*shape, separator string) string {
	names := make([]string, len(members))
	for index, member := range members {
		names[index] = member.name
	}

	return strings.Join(names, separator)
}

// joinedShape is a union or an intersection of the members that ask for
// something: one of them stands for itself, and none asks for nothing.
func joinedShape(kind shapeKind, name string, members []*shape) *shape {
	switch len(members) {
	case settings.EmptyLength:
		return anythingShape()
	case singleMember:
		return members[elementMember]
	default:
		return newShape(kind, name, members...)
	}
}

// withIndex gives a shape the type of the values under its keys, in a copy: the
// shape can belong to a declaration. The copy is filled again when that shape is
// not complete: interface Tree { child?: Tree & Record<string, unknown> }.
func (analyzer *Analyzer) withIndex(current, indexed *shape) *shape {
	if indexed == nil {
		return current
	}

	copied := anythingShape()
	analyzer.fillShape(copied, func() {
		analyzer.waitsFor(current)

		*copied = *current
		copied.indexed, copied.writableKeys = indexed, true
	})

	return copied
}

// literalTypeShape resolves a string, number, boolean or null literal type.
func (analyzer *Analyzer) literalTypeShape(typeNode *shimast.Node) *shape {
	literal := typeNode.AsLiteralTypeNode().Literal

	switch literal.Kind {
	case shimast.KindStringLiteral:
		return literalShape(javaScriptString(literal.Text()))
	case shimast.KindNumericLiteral:
		return numberLiteralShape(literal.Text(), "")
	case shimast.KindTrueKeyword:
		return literalShape("true")
	case shimast.KindFalseKeyword:
		return literalShape("false")
	case shimast.KindNullKeyword:
		return literalShape("null")
	case shimast.KindPrefixUnaryExpression:
		unary := literal.AsPrefixUnaryExpression()
		if unary.Operator == shimast.KindMinusToken && unary.Operand.Kind == shimast.KindNumericLiteral {
			return numberLiteralShape(unary.Operand.Text(), "-")
		}
	default:
	}

	return analyzer.notStructural(typeNode)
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

	return literalShape(sign + string(encoded))
}

// typeLiteralShape resolves an object type written in place: { sku: NonEmptyString }.
func (analyzer *Analyzer) typeLiteralShape(typeNode *shimast.Node) *shape {
	resolved := newShape(shapeObject, nodeText(sourceFileOf(typeNode), typeNode))
	resolved.fields = analyzer.memberFields(typeNode.Members())
	analyzer.addIndexes(resolved, typeNode.Members())

	return resolved
}

// referenceShape resolves a reference to a type alias, an interface or a
// class of the project, or to Array, ReadonlyArray, Map, ReadonlyMap, Set or
// ReadonlySet of the standard library.
func (analyzer *Analyzer) referenceShape(typeNode *shimast.Node) *shape {
	reference := typeNode.AsTypeReferenceNode()

	symbol := resolveTypeSymbol(analyzer.checker, reference.TypeName)
	if symbol == nil || symbol.Flags()&shimast.SymbolFlagsTypeParameter != noFlags ||
		len(symbol.Declarations()) == settings.EmptyLength {
		return analyzer.notStructural(typeNode)
	}

	declaration := symbol.Declarations()[settings.FirstElement]

	file := sourceFileOf(declaration)
	if isStandardLibraryFile(file) {
		return analyzer.standardLibraryShape(typeNode, symbol.Name())
	}

	if !analyzer.projectFiles.has(file) {
		return analyzer.outsideShape(typeNode)
	}

	if typeNode.TypeArguments() != nil {
		return analyzer.notStructural(typeNode)
	}

	return analyzer.declaredShape(typeNode, symbol, declaration)
}

// declaredShape resolves a type alias, interface or class of the project,
// once: a type that refers to itself gets the same shape.
func (analyzer *Analyzer) declaredShape(
	typeNode *shimast.Node,
	symbol *shimast.Symbol,
	declaration *shimast.Node,
) *shape {
	if known, found := analyzer.declaredShapes[declaration]; found {
		return known
	}

	resolved := newShape(shapeObject, symbol.Name())
	resolved.declaration = declaration
	analyzer.declaredShapes[declaration] = resolved

	analyzer.fillShape(resolved, func() {
		switch declaration.Kind {
		case shimast.KindTypeAliasDeclaration:
			analyzer.aliasShape(resolved, declaration)
		case shimast.KindInterfaceDeclaration, shimast.KindClassDeclaration:
			analyzer.addMembers(resolved, symbol.Declarations())
		default:
			*resolved = *analyzer.notStructural(typeNode)
		}
	})

	return resolved
}

// fillShape fills the shape of a declared type. A type that refers to itself is
// met again while it is being filled: a type that extends it, or an alias of it,
// would copy only what is known so far, so it is filled again at the end
// (waitsFor).
func (analyzer *Analyzer) fillShape(resolved *shape, fill func()) {
	open := analyzer.openShapes

	if _, isOpen := open.waiting[resolved]; !isOpen {
		open.waiting[resolved] = nil
	}

	outer := open.filled
	open.filled = &filledShape{shape: resolved, fill: fill, waits: false}

	fill()

	waits := open.filled.waits
	open.filled = outer

	if waits {
		return
	}

	waiting := open.waiting[resolved]
	delete(open.waiting, resolved)

	for _, dependent := range waiting {
		analyzer.fillShape(dependent.shape, dependent.fill)
	}
}

// waitsFor records that the shape being filled copies a part of another one,
// and has to be filled again when that one is not complete.
func (analyzer *Analyzer) waitsFor(copied *shape) {
	open := analyzer.openShapes
	if waiting, isOpen := open.waiting[copied]; isOpen && open.filled != nil {
		open.filled.waits = true
		open.waiting[copied] = append(waiting, open.filled)
	}
}

// openShapes are the shapes of declared types that are being filled.
type openShapes struct {
	// waiting are the shapes that copy a part of one that is not complete.
	waiting map[*shape][]*filledShape
	// filled is the one that is being filled now, or nil.
	filled *filledShape
}

// filledShape is a shape with the function that fills it.
type filledShape struct {
	shape *shape
	fill  func()
	// waits is set when it copies a part of a shape that is not complete.
	waits bool
}

// addMembers gives the shape of an interface or a class its fields and its index
// signatures.
func (analyzer *Analyzer) addMembers(resolved *shape, declarations []*shimast.Node) {
	resolved.fields = analyzer.declarationFields(declarations)
	analyzer.addDeclaredIndexes(resolved, declarations)
}

// aliasShape fills the shape of a type alias of the project with the shape
// of its body, keeping the alias name.
func (analyzer *Analyzer) aliasShape(resolved *shape, declaration *shimast.Node) {
	if declaration.TypeParameters() != nil {
		*resolved = *analyzer.notStructural(declaration.Type())

		return
	}

	body := analyzer.shapeOf(declaration.Type())
	analyzer.waitsFor(body)

	if body.kind == shapeAnything || body.kind == shapeUnsupported || body.kind == shapeScalar {
		*resolved = *body

		return
	}

	name := resolved.name
	*resolved = *body
	resolved.name = name
	resolved.declaration = declaration
}

// standardLibraryShape resolves Array, ReadonlyArray, Map, ReadonlyMap, Set
// and ReadonlySet; every other type of the standard library is not checked
// structurally.
func (analyzer *Analyzer) standardLibraryShape(typeNode *shimast.Node, name string) *shape {
	arguments := typeNode.TypeArguments()
	members := make([]*shape, settings.EmptyLength, len(arguments))

	for _, argument := range arguments {
		members = append(members, analyzer.shapeOf(argument))
	}

	if name == recordTypeName && len(members) == mapMembers {
		resolved := analyzer.outsideShape(typeNode)
		resolved.indexed = members[valueMember]

		return resolved
	}

	if list := sameListShape(name, members, nodeText(sourceFileOf(typeNode), typeNode)); list != nil {
		return list
	}

	build, found := standardLibraryShapes()[name]
	if !found || len(members) != build.arguments {
		return analyzer.outsideShape(typeNode)
	}

	return build.shape(nodeText(sourceFileOf(typeNode), typeNode), members)
}

// sameListShape is the shape of Readonly or NonNullable of a list, or nil: the compiler gives
// both the type of the list itself.
func sameListShape(name string, members []*shape, text string) *shape {
	if len(members) != singleMember || members[elementMember].kind != shapeArray {
		return nil
	}

	switch name {
	case "NonNullable":
		return members[elementMember]
	case "Readonly":
		return readonlyOf(members[elementMember], text)
	default:
		return nil
	}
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

// declarationFields collects the fields of an interface or class of the
// project from all its declarations, with the fields of the types it extends
// first. A field declared again replaces the inherited one.
func (analyzer *Analyzer) declarationFields(declarations []*shimast.Node) []*field {
	var fields []*field

	for _, declaration := range declarations {
		if declaration.Kind != shimast.KindInterfaceDeclaration && declaration.Kind != shimast.KindClassDeclaration {
			continue
		}

		for _, base := range analyzer.baseShapes(declaration) {
			fields = replaceFields(fields, base.fields)
		}

		fields = replaceFields(fields, analyzer.memberFields(declaration.Members()))
	}

	return fields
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

// baseShapes returns the object shapes an interface or class extends.
func (analyzer *Analyzer) baseShapes(declaration *shimast.Node) []*shape {
	var clauses *shimast.NodeList
	if declaration.Kind == shimast.KindInterfaceDeclaration {
		clauses = declaration.AsInterfaceDeclaration().HeritageClauses
	} else {
		clauses = declaration.ClassLikeData().HeritageClauses
	}

	if clauses == nil {
		return nil
	}

	var bases []*shape

	for _, base := range extendedTypes(clauses.Nodes) {
		resolved := analyzer.heritageShape(base)
		analyzer.waitsFor(resolved)

		bases = append(bases, analyzer.objectParts(resolved)...)
	}

	return bases
}

// objectParts are the object shapes whose fields a type has: itself, or the
// members of an intersection.
func (analyzer *Analyzer) objectParts(current *shape) []*shape {
	switch current.kind {
	case shapeObject:
		return []*shape{current}
	case shapeIntersection:
		var parts []*shape

		for _, member := range current.members {
			analyzer.waitsFor(member)

			parts = append(parts, analyzer.objectParts(member)...)
		}

		return parts
	default:
		return nil
	}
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

// heritageShape resolves the type an interface or class extends.
func (analyzer *Analyzer) heritageShape(base *shimast.Node) *shape {
	symbol := resolveTypeSymbol(analyzer.checker, heritageName(base))
	if symbol == nil || len(symbol.Declarations()) == settings.EmptyLength {
		return anythingShape()
	}

	declaration := symbol.Declarations()[settings.FirstElement]
	if isStandardLibraryFile(sourceFileOf(declaration)) && symbol.Name() == recordTypeName &&
		len(base.TypeArguments()) > valueMember {
		resolved := newShape(shapeObject, symbol.Name())
		resolved.indexed, resolved.writableKeys = analyzer.shapeOf(base.TypeArguments()[valueMember]), true

		return resolved
	}

	if base.TypeArguments() != nil {
		return anythingShape()
	}

	if !analyzer.projectFiles.has(sourceFileOf(declaration)) {
		return anythingShape()
	}

	return analyzer.declaredShape(base, symbol, declaration)
}

// heritageName returns the name in a type an interface or class extends.
func heritageName(base *shimast.Node) *shimast.Node {
	switch base.Kind {
	case shimast.KindExpressionWithTypeArguments:
		return base.Expression()
	case shimast.KindTypeReference:
		return base.AsTypeReferenceNode().TypeName
	default:
		return base
	}
}

// memberFields returns the fields of the members of an object type,
// interface or class: properties with their declared types, methods as
// functions, and the parameter properties of a constructor. Static members,
// accessors, private names, computed names and index signatures are not
// fields.
func (analyzer *Analyzer) memberFields(members []*shimast.Node) []*field {
	var fields []*field

	for _, member := range members {
		switch {
		case member.Kind == shimast.KindConstructor:
			fields = append(fields, analyzer.parameterPropertyFields(member)...)
		case isSignature(member) && analyzer.containsContract(member):
			fields = append(fields, &field{
				name:     nodeText(sourceFileOf(member), member),
				shape:    newShape(shapeUnsupported, nodeText(sourceFileOf(member), member)),
				optional: false,
				readonly: true,
				method:   false,
			})
		default:
			if memberField, isField := analyzer.memberField(member); isField {
				fields = append(fields, memberField)
			}
		}
	}

	return fields
}

// addIndexes gives an object the types of the values that the index signatures
// among the members of an object type state.
func (analyzer *Analyzer) addIndexes(resolved *shape, members []*shimast.Node) {
	for _, member := range members {
		if member.Kind == shimast.KindIndexSignature {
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

// addDeclaredIndexes does it for an interface or a class with all its
// declarations: a signature of its own replaces that of a type it extends.
func (analyzer *Analyzer) addDeclaredIndexes(resolved *shape, declarations []*shimast.Node) {
	typed := slices.DeleteFunc(slices.Clone(declarations), isNoType)

	for _, declaration := range typed {
		for _, base := range analyzer.baseShapes(declaration) {
			resolved.inheritIndexes(base)
		}
	}

	for _, declaration := range typed {
		analyzer.addIndexes(resolved, declaration.Members())
	}
}

func (current *shape) inheritIndexes(base *shape) {
	current.writableKeys = current.writableKeys || base.writableKeys
	current.signatures = append(current.signatures, base.signatures...)

	if current.indexed == nil && !base.partlyIndexed {
		current.indexed = base.indexed
	}
}

// isNoType reports whether a declaration is neither an interface nor a class.
func isNoType(declaration *shimast.Node) bool {
	return declaration.Kind != shimast.KindInterfaceDeclaration && declaration.Kind != shimast.KindClassDeclaration
}

// isSignature reports whether a member is an index, call or construct
// signature: not a field, and not checked.
func isSignature(member *shimast.Node) bool {
	return member.Kind == shimast.KindIndexSignature || member.Kind == shimast.KindCallSignature ||
		member.Kind == shimast.KindConstructSignature
}

// memberField is the field a property or method declares, or false for a
// static member, a private or computed name, or any other member.
func (analyzer *Analyzer) memberField(member *shimast.Node) (*field, bool) {
	name, named := fieldName(member)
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
		readonly: isReadonlyMember(member),
		method:   member.Kind == shimast.KindMethodSignature || member.Kind == shimast.KindMethodDeclaration,
	}, true
}

// memberShape returns the shape of a property or method, or false for any
// other member.
func (analyzer *Analyzer) memberShape(member *shimast.Node, name string) (*shape, bool) {
	switch member.Kind {
	case shimast.KindPropertySignature, shimast.KindPropertyDeclaration:
		return analyzer.shapeOf(member.Type()), true
	case shimast.KindMethodSignature, shimast.KindMethodDeclaration:
		return newShape(shapeFunction, name), true
	default:
		return nil, false
	}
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
			method:   false,
		})
	}

	return fields
}

// fieldName returns the name of a member written as an identifier, a
// string literal or a numeric literal.
func fieldName(member *shimast.Node) (string, bool) {
	name := member.Name()
	if name == nil {
		return "", false
	}

	return literalPropertyName(name)
}
