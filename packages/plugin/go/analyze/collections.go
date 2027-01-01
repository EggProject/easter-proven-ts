package analyze

import (
	"slices"
	"strconv"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// weakSetTypeName is the collection of objects that holds them only weakly.
const weakSetTypeName = "WeakSet"

// contentsOf are the types of what a collection of the standard library holds, the key and
// the value of a Map or the element of a Set, for each collection that a type allows.
func contentsOf(collection *shape) [][]*shape {
	if collection == nil {
		return nil
	}

	var contents [][]*shape

	for _, member := range flattened(collection) {
		switch {
		case member.kind == shapeMap || member.kind == shapeSet:
			contents = append(contents, member.members)
		case member.weak != nil:
			contents = append(contents, member.weak)
		default:
		}
	}

	return contents
}

// contentsBehind is contentsOf for the object that a method is called on. The methods that
// store something give back the collection itself, prices.set("tea", 1).set("milk", 2), and
// a class can extend one.
func (prover *prover) contentsBehind(collection *shimast.Node) [][]*shape {
	collection = skipOuter(collection)
	if contents := contentsOf(prover.changedType(collection)); contents != nil {
		return contents
	}

	if collection.Kind == shimast.KindCallExpression && isMemberAccess(skipOuter(collection.Expression())) &&
		prover.analyzer.callsStandardLibrary(collection) && slices.Contains(collectionStores(), standardFunctionOf(
		prover.analyzer.checker.GetResolvedSignature(collection).Declaration()).name) {
		return prover.contentsBehind(skipOuter(collection.Expression()).Expression())
	}

	return prover.contentsOfExtended(collection)
}

// contentsOfExtended is contentsBehind for an object of a class that extends a collection.
func (prover *prover) contentsOfExtended(collection *shimast.Node) [][]*shape {
	declaration := declarationIn(prover.analyzer.checker.GetTypeAtLocation(collection))
	seen := map[*shimast.Node]bool{}

	for declaration != nil && isClassLike(declaration) && !seen[declaration] {
		seen[declaration] = true

		extended := extendedOf(declaration)
		if extended == nil {
			return nil
		}

		name := skipOuter(extended.Expression())
		if name.Kind == shimast.KindIdentifier && slices.Contains(collections(), name.Text()) {
			return contentsOf(prover.analyzer.collectionShape(extended, name.Text()))
		}

		declaration = prover.analyzer.classNamed(name)
	}

	return nil
}

// obligateCollection records that what a method of a Map, a Set, a WeakMap or a WeakSet
// stores has the types of the collection. The declaration of the method names only its type
// parameters, and the type of the object says what they stand for. The same holds for what a new
// collection starts with. What obligateCollected has asked is not asked again.
func (prover *prover) obligateCollection(node, callee, declaration *shimast.Node, arguments []value) {
	if prover.collectionOfGets(node, callee) != nil {
		return
	}

	prover.obligateFirstContents(node, declaration, arguments)

	if !storesInCollection(callee, declaration) {
		return
	}

	for _, contents := range prover.contentsBehind(callee.Expression()) {
		prover.obligateStored(node, contents, arguments, standardFunctionOf(declaration))
	}
}

// storesInCollection reports whether a call is one of a method with which a collection of the
// library stores what it gets.
func storesInCollection(callee, declaration *shimast.Node) bool {
	function := standardFunctionOf(declaration)

	return isMemberAccess(callee) && isStandardLibraryFile(sourceFileOf(declaration)) &&
		slices.Contains(collections(), function.owner) &&
		slices.Contains(append(collectionStores(), insertComputedMethod), function.name)
}

// followCollection follows, after a call that stored objects in a collection, what the function
// writes into them later.
func (prover *prover) followCollection(node, callee, declaration *shimast.Node, arguments []value) {
	if !storesInCollection(callee, declaration) || prover.collectionOfGets(node, callee) != nil {
		return
	}

	given := node.Arguments()
	if spread := slices.IndexFunc(given, isSpread); spread != notFound {
		given = given[:spread]
	}

	for _, contents := range prover.contentsBehind(callee.Expression()) {
		for index, argument := range given[:min(len(contents), len(given))] {
			prover.followHeld(contents[index], argument, arguments[index])
		}
	}
}

// obligateStored records it for the arguments of one call. A spread argument, and the
// function that makes the value of getOrInsertComputed, are values that nobody knows.
func (prover *prover) obligateStored(
	node *shimast.Node, contents []*shape, arguments []value, function standardFunction,
) {
	for index, argument := range node.Arguments()[:min(len(contents), len(node.Arguments()))] {
		where := prover.storedPlace(argument, "argument "+strconv.Itoa(index+singleArgument), node)

		if index == len(contents)-singleMember {
			prover.obligateStrongerPlaces(
				heldNamePrefix+mapTypeName, skipOuter(node.Expression()).Expression(), contents[index:], where)
		}

		switch {
		case isSpread(argument):
			prover.obligateUnseen(contents[index:], where)

			return
		case function.name == insertComputedMethod && index == valueMember:
			prover.obligateComputed(contents[index], argument, where)
		default:
			prover.obligateHeld(contents[index], arguments[index], where)
		}
	}
}

// followHeld follows an object that a collection holds until the function returns: another name
// of the object with a weaker type can change it there. Nothing else shows the collection, so an
// object of the type that it asks for stands for what it holds.
func (prover *prover) followHeld(content *shape, argument *shimast.Node, stored value) {
	inner, _ := optionalInner(content)
	if holdsNoObject(inner) || !prover.analyzer.hasConditions(inner) {
		return
	}

	label := "value " + nodeText(prover.file, argument) + " of a collection"
	held := shapedObject(inner, label)

	prover.heldByWeaker(inner, stored, held.identity)
	prover.recordBorrowed(label, inner, objectOf(held))
}

// obligateUnseen records it for values that nobody knows.
func (prover *prover) obligateUnseen(contents []*shape, where place) {
	for _, content := range contents {
		prover.obligateHeld(content, unknownValue(), where)
	}
}

// obligateComputed records it for the result of a function: its own proof shows that the
// result has the declared type.
func (prover *prover) obligateComputed(content *shape, function *shimast.Node, where place) {
	written := skipOuter(function)
	if isFunctionExpression(written) && written.Type() != nil &&
		prover.analyzer.fulfils(prover.analyzer.shapeOf(written.Type()), content, map[shapePair]bool{}) {
		return
	}

	prover.obligateHeld(content, unknownValue(), where)
}

// obligateHeld records that a value which a collection gets has the type of its contents.
func (prover *prover) obligateHeld(content *shape, stored value, where place) {
	if !prover.analyzer.hasConditions(content) {
		prover.obligateAddedSetters(content, stored, where)
		prover.obligatePlainAdded(content, stored, where)

		return
	}

	if !isSpread(where.node) &&
		(prover.keepsWritten(content, where.node, stored) || prover.keepsType(content, where.node, &stored)) {
		prover.obligateAddedSetters(content, stored, where)

		return
	}

	prover.obligateShape(content, stored, where)
}

// keepsType is keepsWritten for an array whose elements the prover does not know, by the type
// of all that its name gets.
func (prover *prover) keepsType(content *shape, stored *shimast.Node, known *value) bool {
	if known.array == nil || known.array.element != nil || known.array.given != nil || known.array.snapshot.literal {
		return false
	}

	own := prover.objectType(stored)

	return own != nil && prover.analyzer.fulfils(own, content, map[shapePair]bool{})
}

func (prover *prover) storedPlace(stored *shimast.Node, what string, call *shimast.Node) place {
	callee := ofCallee + nodeText(prover.file, skipOuter(call.Expression()))

	return place{
		node: stored, target: target(what, callee, passesPrefix+what, equalsText),
		path: "", condition: nil, optional: false, written: false,
	}
}

// obligateFirstContents records that what a new collection holds at first has the types
// written at the call: new Map<string, PositiveNumber>([["tea", 1]]), or those of the class
// that extends it, for super([["tea", 1]]).
func (prover *prover) obligateFirstContents(node, declaration *shimast.Node, arguments []value) {
	name, isConstructor := strings.CutSuffix(standardFunctionOf(declaration).owner, "Constructor")
	if !isConstructor || !isStandardLibraryFile(sourceFileOf(declaration)) ||
		!slices.Contains(collections(), name) || len(node.Arguments()) != singleArgument {
		return
	}

	made := madeCollection(node)

	list, given := node.Arguments()[settings.FirstElement], arguments[settings.FirstElement]
	if made == nil || len(made.TypeArguments()) == settings.EmptyLength || isWrittenNothing(given) {
		return
	}

	for _, contents := range contentsOf(prover.analyzer.collectionShape(made, name)) {
		prover.obligateList(node, list, given, contents)
	}
}

// madeCollection is the node with the type arguments of a collection that is made: new Map(...),
// or what the class with super(...) extends.
func madeCollection(node *shimast.Node) *shimast.Node {
	if node.Kind == shimast.KindCallExpression {
		return extendedNode(node)
	}

	return node
}

// isWrittenNothing reports whether a value is undefined or null.
func isWrittenNothing(given value) bool { return isUndefined(given) || isWrittenNull(given) }

// obligateList records it for the list from which a collection is made: for each written
// element, or for a list of another type for all of them at once.
func (prover *prover) obligateList(node, list *shimast.Node, given value, contents []*shape) {
	where := prover.storedPlace(list, "entries", node)
	written := skipOuter(list)

	if written.Kind != shimast.KindArrayLiteralExpression || slices.ContainsFunc(written.Elements(), isSpread) ||
		given.array == nil {
		switch {
		case given.isUnchecked():
			prover.obligateUnknown(contents[elementMember], where, "entries"+uncheckedReason)
		case !prover.holdsContents(list, contents):
			prover.obligateUnseen(contents, where)
		case len(contents) == singleMember:
			prover.obligateNoAny(arrayShape(contents[elementMember]), where)
			prover.obligateSetters(newShape(shapeArray, contents[elementMember].name, contents...), given, where)
		default:
		}

		return
	}

	prover.obligateElements(node, written, prover.snapshotOf(given.array).parts, contents)
}

// obligateElements records it for the elements that are written at the call.
func (prover *prover) obligateElements(node, written *shimast.Node, parts []arrayPart, contents []*shape) {
	for index, part := range parts {
		element := written.Elements()[index]
		path := "entries[" + strconv.Itoa(index) + "]"

		if len(contents) == singleMember {
			prover.obligateHeld(contents[elementMember], part.value, prover.storedPlace(element, path, node))
		} else {
			prover.obligateEntry(node, element, part.value, contents, path)
		}
	}
}

// obligateEntry records it for one entry [key, value].
func (prover *prover) obligateEntry(
	node, entry *shimast.Node, given value, contents []*shape, path string,
) {
	written := skipOuter(entry)
	isWritten := written.Kind == shimast.KindArrayLiteralExpression && given.array != nil &&
		len(written.Elements()) == len(contents) && !slices.ContainsFunc(written.Elements(), isSpread)

	for index, content := range contents {
		if !isWritten {
			prover.obligateHeld(content, unknownValue(), prover.storedPlace(entry, path, node))

			continue
		}

		prover.obligateHeld(content, prover.snapshotOf(given.array).parts[index].value,
			prover.storedPlace(written.Elements()[index], path+"["+strconv.Itoa(index)+"]", node))
	}
}

// holdsContents reports whether the written type of a list shows the types of the contents:
// new Set<Price>(prices), where prices is a Price[], a Set<Price> or a Map.
func (prover *prover) holdsContents(list *shimast.Node, contents []*shape) bool {
	held := prover.elementTypeOf(prover.analyzer.checkedType(list))
	if held == nil || len(contents) == mapMembers && len(held.members) != mapMembers {
		return false
	}

	parts := []*shape{held}
	if len(contents) == mapMembers {
		parts = held.members
	}

	for index, content := range contents {
		if !prover.analyzer.fulfils(parts[index], content, map[shapePair]bool{}) {
			return false
		}
	}

	return true
}
