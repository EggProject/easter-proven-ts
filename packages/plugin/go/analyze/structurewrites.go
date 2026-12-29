package analyze

import (
	"slices"
	"strconv"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// partIndex are the places of the program that read or write fields, by the name of the
// field. An alias of an object is not followed: every write of a field names the field,
// whatever variable holds the object.
type partIndex struct {
	reads  map[string][]*shimast.Node
	writes map[string][]*shimast.Node
	// general is the first place that can write any field of any object.
	general *obstacle
	// lists are values that can be an array which is a part, although no name shows it.
	lists []*shimast.Node
	// growths are the lists into which a value goes that is no number and no text.
	growths []*shimast.Node
	// grown are the lists that get a value, also a number or a text.
	grown []*shimast.Node
	// numbered are the writes under a key of type number, which can name a field such as "0".
	numbered []*shimast.Node
}

// The reasons why a place keeps a proof from being made.
const (
	writesAnyField  = "can write any field of an object"
	writesPart      = "writes a part of an object that was already made"
	changesPartList = "can put something into a list that is a part of an object"
)

// partsIndex reads all files of the program once.
func (found *structures) partsIndex() *partIndex {
	if found.index != nil {
		return found.index
	}

	found.index = &partIndex{
		reads: map[string][]*shimast.Node{}, writes: map[string][]*shimast.Node{}, lists: nil, general: nil,
		grown: nil, growths: nil, numbered: nil,
	}

	for _, file := range found.analyzer.program.SourceFiles() {
		if found.analyzer.isProjectFile(file) && !file.IsDeclarationFile {
			found.noteFile(file)
		}
	}

	return found.index
}

// noteFile adds the nodes of a file to the index. A type runs no code.
func (found *structures) noteFile(file *shimast.SourceFile) {
	var visit func(node *shimast.Node) bool

	visit = func(node *shimast.Node) bool {
		if isTypeNode(node) && node.Kind != shimast.KindExpressionWithTypeArguments {
			return false
		}

		found.note(node)
		node.ForEachChild(visit)

		return false
	}

	file.AsNode().ForEachChild(visit)
}

// note adds a node to the index.
func (found *structures) note(node *shimast.Node) {
	switch node.Kind {
	case shimast.KindPropertyAccessExpression, shimast.KindElementAccessExpression:
		found.noteAccess(node)
	case shimast.KindBindingElement:
		found.noteBinding(node)
	case shimast.KindAsExpression, shimast.KindTypeAssertionExpression:
		found.noteAssertion(node)
	case shimast.KindIdentifier:
		if found.givesTools(node) {
			found.noteGeneral(node)
		}
	case shimast.KindPropertyAssignment, shimast.KindShorthandPropertyAssignment:
		found.noteProperty(node)
	case shimast.KindPropertyDeclaration, shimast.KindParameter:
		found.noteDerivedField(node)
	default:
	}
}

func (found *structures) noteGeneral(node *shimast.Node) {
	if found.index.general == nil {
		found.index.general = &obstacle{node: node, reason: writesAnyField}
	}
}

// givesTools reports whether a name of the library gives something with which code can
// write any field, or read a part without its name. A name that is only called or read in
// place is judged where this stands.
func (found *structures) givesTools(name *shimast.Node) bool {
	switch name.Text() {
	case proxyClass, "eval", "Function":
		return found.isOfLibrary(name)
	case objectTypeName, reflectObject, jsonObject:
		use := withOuter(name).Parent

		return (!isMemberRead(use) || skipOuter(use.Expression()) != name) && !isComparedClass(name) &&
			found.isOfLibrary(name)
	default:
		return false
	}
}

// isOfLibrary reports whether a name can stand for a variable of the library. The program
// can add declarations to one.
func (found *structures) isOfLibrary(name *shimast.Node) bool {
	symbol := found.analyzer.valueSymbol(name)

	return symbol != nil && slices.ContainsFunc(symbol.Declarations(), func(declaration *shimast.Node) bool {
		return isStandardLibraryFile(sourceFileOf(declaration))
	})
}

// isComparedClass reports whether a name stands behind instanceof.
func isComparedClass(name *shimast.Node) bool {
	return name.Parent.Kind == shimast.KindBinaryExpression &&
		name.Parent.AsBinaryExpression().OperatorToken.Kind == shimast.KindInstanceOfKeyword &&
		name.Parent.AsBinaryExpression().Right == name
}

// noteProperty records the names that a pattern of an assignment reads, as in
// ({ children: list } = tree), and an object with prototypes of its own.
func (found *structures) noteProperty(property *shimast.Node) {
	name := property.Name()
	if name.Kind == shimast.KindIdentifier && name.Text() == ancestorMember ||
		name.Kind == shimast.KindStringLiteral && nameText(name) == ancestorMember {
		found.noteGeneral(property)
	}

	if isAssignmentTarget(property.Parent) {
		// What the pattern writes is not followed: only a value that is no list is safe.
		found.index.lists = append(found.index.lists, property)
	}
}

// noteDerivedField records a field that a class with a base gives its object, which can be
// an old one.
func (found *structures) noteDerivedField(field *shimast.Node) {
	class := classOfField(field)
	if class == nil || extendedBy(class) == nil || field.Kind == shimast.KindPropertyDeclaration &&
		(field.Initializer() == nil || found.arePlain(field.Initializer())) {
		return
	}

	if name, isKnown := propertyName(field); isKnown {
		found.index.writes[name] = append(found.index.writes[name], field)
	} else {
		found.noteGeneral(field)
	}
}

// classOfField is the class whose objects get a field from a declaration or from a
// parameter of the constructor, or nil when it is neither.
func classOfField(field *shimast.Node) *shimast.Node {
	switch {
	case field.Kind == shimast.KindPropertyDeclaration && isClass(field.Parent):
		return field.Parent
	case field.Kind == shimast.KindParameter && field.Parent.Kind == shimast.KindConstructor &&
		field.ModifierFlags() != noFlags:
		return field.Parent.Parent
	default:
		return nil
	}
}

func (found *structures) noteBinding(element *shimast.Node) {
	if element.Parent.Kind != shimast.KindObjectBindingPattern {
		return
	}

	name, isKnown := found.bindingName(element)

	switch {
	case element.AsBindingElement().DotDotDotToken != nil:
	case !isKnown || slices.Contains(growingListMethods(), name) && !found.isOwnMember(found.bindingSymbol(element)):
		found.noteGeneral(element)
	default:
		found.index.reads[name] = append(found.index.reads[name], element)
	}
}

// noteAssertion records a value that an assertion makes a list: the type of its
// variable does not show that it can be one.
func (found *structures) noteAssertion(assertion *shimast.Node) {
	analyzer := found.analyzer
	inner := skipOuter(assertion)

	if withOuter(assertion) != withOuter(inner) || inner.Kind == shimast.KindCallExpression && found.readsText(inner) ||
		inner.Kind == shimast.KindArrayLiteralExpression ||
		!analyzer.mayHoldList(analyzer.checker.GetTypeAtLocation(assertion)) ||
		analyzer.isArrayLike(analyzer.presentType(inner)) {
		return
	}

	found.index.lists = append(found.index.lists, inner)
}

// isOwnMember reports whether a member is declared by the program and not by the library.
func (*structures) isOwnMember(member *shimast.Symbol) bool {
	return member != nil && len(member.Declarations()) > settings.EmptyLength &&
		!slices.ContainsFunc(member.Declarations(), func(declaration *shimast.Node) bool {
			return isStandardLibraryFile(sourceFileOf(declaration))
		})
}

// noteAccess records what an access reads or writes.
func (found *structures) noteAccess(access *shimast.Node) {
	analyzer := found.analyzer
	name, isKnown := analyzer.accessedName(access)

	found.noteElement(access)

	if access.Kind == shimast.KindElementAccessExpression && !isKnown {
		found.noteUnknownName(access)

		return
	}

	if found.changesObjects(access, name) {
		found.noteGeneral(access)

		return
	}

	if slices.Contains(growingListMethods(), name) && !found.isOwnMember(found.memberSymbol(access, name)) {
		found.noteGrowth(access)
	}

	if isWriteTarget(access) {
		found.noteWrite(access, name)
	}

	found.index.reads[name] = append(found.index.reads[name], access)
}

// noteWrite records a write into a field with a known name.
func (found *structures) noteWrite(access *shimast.Node, name string) {
	if name == lengthProperty {
		found.index.grown = append(found.index.grown, access.Expression())
	}

	if !found.buildsObject(access) && !found.writesPrimitive(access) {
		found.index.writes[name] = append(found.index.writes[name], access)
	}
}

// noteElement records a write under a key: it can put a value into a list.
func (found *structures) noteElement(access *shimast.Node) {
	if access.Kind != shimast.KindElementAccessExpression || !isWriteTarget(access) {
		return
	}

	found.index.grown = append(found.index.grown, access.Expression())

	if !found.writesPrimitive(access) {
		found.index.growths = append(found.index.growths, access.Expression())
	}
}

// noteGrowth records a method that puts values into a list. One that is not called in
// place can run on any list.
func (found *structures) noteGrowth(access *shimast.Node) {
	call := callOf(access)
	if call == nil || call.Kind != shimast.KindCallExpression {
		found.noteGeneral(access)

		return
	}

	if !found.arePlain(call.Arguments()...) {
		found.index.growths = append(found.index.growths, access.Expression())
	}

	found.index.grown = append(found.index.grown, access.Expression())
}

// noteUnknownName records an access whose name only the run knows.
func (found *structures) noteUnknownName(access *shimast.Node) {
	analyzer := found.analyzer
	key := access.AsElementAccessExpression().ArgumentExpression

	switch {
	case analyzer.isNumberType(key) && accessedNameIs(access.Expression(), prototypeMember):
		found.noteGeneral(access)
	case analyzer.isNumberType(key):
		// Whoever uses a list is followed. In another object the number is the name of a field.
		if isWriteTarget(access) && !found.writesPrimitive(access) {
			found.index.numbered = append(found.index.numbered, access)
		}
	case isWriteTarget(access) && !found.writesPrimitive(access), callOf(access) != nil:
		found.noteGeneral(access)
	case analyzer.mayHoldList(analyzer.checker.GetTypeAtLocation(access)):
		found.index.lists = append(found.index.lists, access)
	default:
	}
}

func accessedNameIs(node *shimast.Node, name string) bool {
	node = skipOuter(node)

	return node.Kind == shimast.KindPropertyAccessExpression && node.Name().Text() == name
}

// changesObjects reports whether an access names a function of the library that writes
// fields, or something that changes what every object has.
func (found *structures) changesObjects(access *shimast.Node, name string) bool {
	switch name {
	case ancestorMember, getterDefiner, "__defineSetter__":
		return true
	case constructorMember:
		return !accessedNameIs(withOuter(access).Parent, "name") && !found.isOwnMember(found.memberSymbol(access, name))
	case objectTypeName, reflectObject, jsonObject, proxyClass, "eval", "Function":
		// Such as globalThis.Object.
		return !found.isOwnMember(found.memberSymbol(access, name))
	default:
	}

	object := skipOuter(access.Expression())
	if accessedNameIs(object, prototypeMember) {
		return isWriteTarget(access)
	}

	return object.Kind == shimast.KindIdentifier && found.isOfLibrary(object) &&
		found.changesWith(object.Text(), listedCallOf(access), name)
}

// changesWith is changesObjects for a function of an object of the library.
func (found *structures) changesWith(object string, call *shimast.Node, name string) bool {
	switch object {
	case reflectObject:
		return !slices.Contains([]string{"ownKeys", hasMethod, prototypeMethod}, name)
	case jsonObject:
		return name == stringifyMethod && !readsWithoutFunction(call)
	case objectTypeName:
		return found.changesWithObject(call, name)
	default:
		return false
	}
}

// changesWithObject is changesObjects for a function of Object.
func (found *structures) changesWithObject(call *shimast.Node, name string) bool {
	switch name {
	case assignMethod:
		return !assignsToNewObject(call)
	case valuesMethod, entriesMethod:
		return call == nil || found.givesLists(call, name)
	default:
		return slices.Contains([]string{
			"defineProperty", "defineProperties", setterOfPrototype, descriptorMethod, "getOwnPropertyDescriptors",
		}, name)
	}
}

// givesLists reports whether the values that Object.values or Object.entries give can be
// lists: they are parts of an object, and nothing names their fields.
func (found *structures) givesLists(call *shimast.Node, name string) bool {
	analyzer := found.analyzer
	given := analyzer.typeArguments(analyzer.checker.GetTypeAtLocation(call))

	if name == entriesMethod && len(given) == singleArgument {
		given = analyzer.typeArguments(given[settings.FirstElement])
	}

	return len(given) == settings.EmptyLength || analyzer.mayHoldList(given[len(given)-singleArgument])
}

// readsWithoutFunction reports whether a call of JSON.stringify gives no part to a function.
func readsWithoutFunction(call *shimast.Node) bool {
	return call != nil && len(call.Arguments()) > settings.EmptyLength &&
		!slices.ContainsFunc(call.Arguments(), isSpread) && (len(call.Arguments()) == singleArgument ||
		skipOuter(call.Arguments()[settings.SecondArgument]).Kind == shimast.KindNullKeyword)
}

// assignsToNewObject reports whether a call of Object.assign writes into a literal.
func assignsToNewObject(call *shimast.Node) bool {
	return call != nil && len(call.Arguments()) > settings.EmptyLength &&
		skipOuter(call.Arguments()[settings.FirstArgument]).Kind == shimast.KindObjectLiteralExpression
}

// buildsObject reports whether a write gives a field of this its value in a constructor.
// The object of a class with a base can be an old one: the constructor of the base can
// return any object.
func (*structures) buildsObject(access *shimast.Node) bool {
	function := outerFunction(access)

	return skipOuter(access.Expression()).Kind == shimast.KindThisKeyword && function != nil &&
		function.Kind == shimast.KindConstructor && assignedValue(access) != nil &&
		classAround(access) == function.Parent && extendedBy(function.Parent) == nil
}

// writesPrimitive reports whether a write gives a field a value that has no parts.
func (found *structures) writesPrimitive(target *shimast.Node) bool {
	parent := withOuter(target).Parent

	switch parent.Kind {
	case shimast.KindDeleteExpression, shimast.KindPrefixUnaryExpression, shimast.KindPostfixUnaryExpression:
		return true
	case shimast.KindBinaryExpression:
		written, _ := writtenValue(target)

		return written != nil && found.arePlain(written)
	default:
		return false
	}
}

// arePlain reports whether values have no parts, whatever an assertion somewhere else says about
// the type of a variable that holds one.
func (found *structures) arePlain(values ...*shimast.Node) bool {
	return !slices.ContainsFunc(values, func(value *shimast.Node) bool {
		return !found.isPlain(value, map[*shimast.Symbol]bool{})
	})
}

// isPlain is arePlain for one value. It takes a variable that it meets again as proven: its other
// values decide.
func (found *structures) isPlain(value *shimast.Node, seen map[*shimast.Symbol]bool) bool {
	analyzer := found.analyzer
	if !analyzer.arePrimitive([]*shimast.Node{value}) {
		return false
	}

	value = skipOuter(value)

	switch value.Kind {
	case shimast.KindIdentifier:
		return analyzer.trustOf(value).checked || found.holdsPlain(value, seen)
	case shimast.KindConditionalExpression:
		choice := value.AsConditionalExpression()

		return found.isPlain(choice.WhenTrue, seen) && found.isPlain(choice.WhenFalse, seen)
	case shimast.KindBinaryExpression:
		return found.givesPlain(value.AsBinaryExpression(), seen)
	case shimast.KindPropertyAccessExpression, shimast.KindElementAccessExpression, shimast.KindAwaitExpression,
		shimast.KindCallExpression:
		return analyzer.trustOf(value).checked
	case shimast.KindPrefixUnaryExpression, shimast.KindPostfixUnaryExpression, shimast.KindTemplateExpression,
		shimast.KindTypeOfExpression, shimast.KindVoidExpression, shimast.KindDeleteExpression:
		return true
	default:
		return isPrimitiveLiteral(value)
	}
}

// givesPlain is isPlain for the result of an operation with two sides.
func (found *structures) givesPlain(operation *shimast.BinaryExpression, seen map[*shimast.Symbol]bool) bool {
	return calculates(operation.OperatorToken.Kind) || found.isPlain(operation.Right, seen) &&
		(!skipsRightSide(operation.OperatorToken.Kind) || found.isPlain(operation.Left, seen))
}

// holdsPlain is isPlain for every value that a variable without a written type gets.
func (found *structures) holdsPlain(name *shimast.Node, seen map[*shimast.Symbol]bool) bool {
	symbol := found.analyzer.valueSymbol(name)
	if symbol != nil && symbol.Name() == undefinedText || seen[symbol] {
		return true
	}

	if !showsItsValues(symbol) {
		return false
	}

	seen[symbol] = true

	first := symbol.ValueDeclaration().Initializer()
	places, isKnown := found.analyzer.placesNaming(symbol)

	return isKnown && (first == nil || found.isPlain(first, seen)) &&
		!slices.ContainsFunc(places, func(place *shimast.Node) bool {
			return isWriteTarget(place) && !found.writesPlain(place, seen)
		})
}

// showsItsValues reports whether the declaration and the assignments of a variable are all places
// that give it a value.
func showsItsValues(symbol *shimast.Symbol) bool {
	if !isDeclaredOnce(symbol) {
		return false
	}

	declaration := symbol.ValueDeclaration()

	return declaration.Kind == shimast.KindVariableDeclaration && !getsHiddenValue(declaration) &&
		(declaration.Initializer() != nil || declaration.Parent.Parent.Kind != shimast.KindForOfStatement)
}

// writesPlain is isPlain for what a place writes into a variable.
func (found *structures) writesPlain(place *shimast.Node, seen map[*shimast.Symbol]bool) bool {
	switch withOuter(place).Parent.Kind {
	case shimast.KindPrefixUnaryExpression, shimast.KindPostfixUnaryExpression:
		return true
	default:
		written, _ := writtenValue(place)

		return written != nil && found.isPlain(written, seen)
	}
}

// unchangedNames is the first place at which a part with one of some names can change
// after its object was made, or nil when no place can.
func (found *structures) unchangedNames(names []string) *obstacle {
	return found.unchangedParts(names, false)
}

// writeOf is the first place that can write a field with a name, or nil.
func (index *partIndex) writeOf(name string) *shimast.Node {
	if writes := index.writes[name]; len(writes) > settings.EmptyLength {
		return writes[settings.FirstElement]
	}

	if len(index.numbered) > settings.EmptyLength && isNumberName(name) {
		return index.numbered[settings.FirstElement]
	}

	return nil
}

// unchangedParts is unchangedNames, for keepsSize also with the places that put a number
// or a text into a list which is a part.
func (found *structures) unchangedParts(names []string, keepsSize bool) *obstacle {
	key := strconv.FormatBool(keepsSize) + keyOf(names)
	if known, isKnown := found.unchanged[key]; isKnown {
		return known
	}

	index := found.partsIndex()
	if index.general != nil {
		found.unchanged[key] = index.general

		return index.general
	}

	search := found.newListSearch(keepsSize)
	search.follow(index.lists...)

	for _, name := range names {
		if write := index.writeOf(name); write != nil {
			search.stop(write, writesPart)
		}

		search.addName(name)
	}

	found.unchanged[key] = search.run()

	return found.unchanged[key]
}
