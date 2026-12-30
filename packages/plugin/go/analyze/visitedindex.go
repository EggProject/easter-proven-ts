package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// storedValue is a place of the program that puts a value into an object, a list, a Set or a Map.
type storedValue struct {
	// place is the code that stores the value.
	place *shimast.Node
	// object is the expression or the literal that gets the value, or nil when it can be every one.
	object *shimast.Node
	// value is the stored expression, also a spread one, or nil when it is not known.
	value *shimast.Node
	// key is the expression of a key that only the run knows.
	key *shimast.Node
}

// insertion is a call such as seen.add(node) or results.set(node, total).
type insertion struct {
	call *shimast.Node
	// kept is the expression of the Set or the Map, and value the value that it has afterwards. Both are
	// nil when the program does not show them.
	kept, value *shimast.Node
	// result is what a Map holds for the value, or nil.
	result *shimast.Node
	isMap  bool
}

// storeIndex are all places of the program that store values. An object is found under every name,
// because the values that an expression can stand for are followed (canMeet).
type storeIndex struct {
	// named are the values by the name of the field that gets them.
	named map[string][]storedValue
	// unnamed are the values under a key that only the run knows.
	unnamed []storedValue
	// elements are the values that lists get.
	elements   []storedValue
	insertions []*insertion
	// byCall finds an insertion by its call (insertionAt).
	byCall map[*shimast.Node]*insertion
	// removals take values out of a Set or a Map. The object is nil when it can be every one.
	removals []storedValue
	// reorders are the calls that put the elements of a list at other places.
	reorders []storedValue
	// general are the places that can write any field of any object, and copies those that give an
	// object the fields of another one.
	general []*shimast.Node
	copies  []*shimast.Node
}

const (
	clearMethod  = "clear"
	deleteMethod = "delete"
)

// storesIndex reads all files of the program once.
func (found *structures) storesIndex() *storeIndex {
	if found.stores != nil {
		return found.stores
	}

	found.stores = &storeIndex{
		named: map[string][]storedValue{}, unnamed: nil, elements: nil, insertions: nil, byCall: nil, removals: nil,
		reorders: nil, general: nil, copies: nil,
	}

	for _, file := range found.analyzer.program.SourceFiles() {
		if found.analyzer.isProjectFile(file) && !file.IsDeclarationFile {
			found.storesIn(file.AsNode())
		}
	}

	return found.stores
}

func (found *structures) storesIn(node *shimast.Node) {
	node.ForEachChild(func(part *shimast.Node) bool {
		if !isTypeNode(part) || part.Kind == shimast.KindExpressionWithTypeArguments {
			found.storesAt(part)
			found.storesIn(part)
		}

		return false
	})
}

// storesAt adds what a node itself stores.
func (found *structures) storesAt(node *shimast.Node) {
	index := found.stores

	switch node.Kind {
	case shimast.KindPropertyAccessExpression, shimast.KindElementAccessExpression:
		found.storesByAccess(node)
	case shimast.KindObjectLiteralExpression:
		found.storesInLiteral(node)
	case shimast.KindBindingElement:
		found.storesByBinding(node)
	case shimast.KindPropertyDeclaration, shimast.KindParameter, shimast.KindJsxAttribute:
		index.storesByDeclaration(node)
	case shimast.KindJsxSpreadAttribute:
		index.copies = append(index.copies, node)
	case shimast.KindIdentifier:
		if found.givesTools(node) {
			index.general = append(index.general, node)
		}
	default:
	}
}

// storesByDeclaration adds the value that a field gets where it is declared.
func (index *storeIndex) storesByDeclaration(node *shimast.Node) {
	switch {
	case node.Kind == shimast.KindJsxAttribute:
		index.addMember(node, nil, nil)
	case node.Kind == shimast.KindPropertyDeclaration && node.Initializer() != nil:
		index.addMember(node, nil, node.Initializer())
	case node.Kind == shimast.KindParameter && classOfField(node) != nil:
		index.addMember(node, nil, node.Name())
	default:
	}
}

// addMember adds the value that a declaration or a literal gives a member.
func (index *storeIndex) addMember(member, object, value *shimast.Node) {
	stored := storedValue{place: member, object: object, value: value, key: nil}

	if member.Kind == shimast.KindPropertyDeclaration {
		// The class runs the value, and the code around the class the declaration.
		stored.place = value
	}

	name := member.Name()

	switch {
	case name == nil:
	case name.Kind == shimast.KindComputedPropertyName:
		stored.key = name.Expression()
		index.unnamed = append(index.unnamed, stored)
	default:
		index.named[nameText(name)] = append(index.named[nameText(name)], stored)
	}
}

// storesInLiteral adds the members of a literal. The parts of the pattern of an assignment are read
// and not stored: one that reads a method can call it on every object.
func (found *structures) storesInLiteral(literal *shimast.Node) {
	index := found.stores
	isPattern := isAssignmentTarget(literal)

	for _, property := range literal.AsObjectLiteralExpression().Properties.Nodes {
		switch {
		case isPattern && property.Name() != nil:
			index.takesMethod(property, nameText(property.Name()))
		case property.Kind == shimast.KindSpreadAssignment:
			index.copies = append(index.copies, literal)
		case !isPattern:
			index.addMember(property, literal, assignedInLiteral(property))
		default:
		}
	}
}

func (found *structures) storesByBinding(element *shimast.Node) {
	if element.Parent.Kind != shimast.KindObjectBindingPattern {
		return
	}

	if element.AsBindingElement().DotDotDotToken != nil {
		found.stores.copies = append(found.stores.copies, element)

		return
	}

	if name, isKnown := found.bindingName(element); isKnown {
		found.stores.takesMethod(element, name)
	} else {
		found.stores.general = append(found.stores.general, element)
	}
}

// takesMethod adds a method that is taken from its object and not called in place: it can run for
// every object.
func (index *storeIndex) takesMethod(place *shimast.Node, name string) {
	stored := storedValue{place: place, object: nil, value: nil, key: nil}

	switch {
	case slices.Contains(growingListMethods(), name):
		index.elements = append(index.elements, stored)
	case slices.Contains(reorderingMethods(), name):
		index.reorders = append(index.reorders, stored)
	case slices.Contains(insertingMethods(), name):
		index.insertions = append(index.insertions, &insertion{
			call: place, kept: nil, value: nil, result: nil, isMap: name != addMethod,
		})
	case name == clearMethod || name == deleteMethod:
		index.removals = append(index.removals, stored)
	default:
	}
}

// insertingMethods put a value into a Set or a Map.
func insertingMethods() []string {
	return []string{addMethod, setMethod, getOrInsertMethod, getOrInsertComputedMethod}
}

// reorderingMethods put elements of a list at other places.
func reorderingMethods() []string {
	return []string{sortMethod, reverseMethod, copyWithinMethod, spliceMethod, unshiftMethod}
}

func (found *structures) storesByAccess(access *shimast.Node) {
	index, object := found.stores, access.Expression()
	name, isKnown := found.analyzer.accessedName(access)

	if isWriteTarget(access) && withOuter(access).Parent.Kind != shimast.KindDeleteExpression {
		found.storesByWrite(access)
	}

	switch call := listedCallOf(access); {
	case !isKnown:
		found.storesByUnknownName(access)
	case found.changesObjects(access, name) || found.copiesInto(access, name):
		index.general = append(index.general, access)
	case call == nil:
		index.takesMethod(access, name)
	default:
		index.storesByMethod(call, object, name)
	}
}

// storesByUnknownName adds what an access in brackets can do whose key can name every method.
func (found *structures) storesByUnknownName(access *shimast.Node) {
	index := found.stores

	if callOf(access) != nil {
		unknown := storedValue{place: access, object: access.Expression(), value: nil, key: nil}
		index.elements = append(index.elements, unknown)
		index.removals = append(index.removals, unknown)
		index.reorders = append(index.reorders, unknown)
		index.insertions = append(index.insertions, &insertion{
			call: access, kept: access.Expression(), value: nil, result: nil, isMap: true,
		})

		return
	}

	if !found.analyzer.isNumberType(access.AsElementAccessExpression().ArgumentExpression) &&
		found.analyzer.typeMayBeCallable(found.analyzer.checker.GetTypeAtLocation(access)) {
		for _, method := range slices.Concat(insertingMethods(), []string{pushMethod, sortMethod, clearMethod}) {
			index.takesMethod(access, method)
		}
	}
}

// storesByWrite adds the value that an assignment gives a member. An element of a list has no name.
func (found *structures) storesByWrite(access *shimast.Node) {
	index := found.stores
	stored := storedValue{place: access, object: access.Expression(), value: assignedPlainly(access), key: nil}

	if access.Kind == shimast.KindElementAccessExpression {
		index.elements = append(index.elements, stored)
	}

	if name, isKnown := found.analyzer.accessedName(access); isKnown {
		index.named[name] = append(index.named[name], stored)
	} else {
		stored.key = access.AsElementAccessExpression().ArgumentExpression
		index.unnamed = append(index.unnamed, stored)
	}
}

// assignedPlainly is the value that an assignment stores as it is, or nil when it calculates one or
// when a pattern gives it.
func assignedPlainly(target *shimast.Node) *shimast.Node {
	value, _ := writtenValue(target)
	if value == nil {
		return nil
	}

	operator := withOuter(target).Parent.AsBinaryExpression().OperatorToken.Kind
	if operator != shimast.KindEqualsToken && !isLogicalAssignment(operator) {
		return nil
	}

	return value
}

// storesByMethod adds what a method puts into its object, by its name alone: which object it is, is
// asked where the value is read.
func (index *storeIndex) storesByMethod(call, object *shimast.Node, name string) {
	arguments := call.Arguments()
	moved := storedValue{place: call, object: object, value: nil, key: nil}

	switch {
	case slices.Contains(growingListMethods(), name):
		for _, argument := range storedArguments(arguments, name) {
			index.elements = append(index.elements, storedValue{place: call, object: object, value: argument, key: nil})
		}
	case slices.Contains(insertingMethods(), name):
		index.insertions = append(index.insertions, insertionBy(call, object, name))
	case name == clearMethod || name == deleteMethod:
		index.removals = append(index.removals, moved)
	default:
	}

	if slices.Contains(reorderingMethods(), name) {
		index.reorders = append(index.reorders, moved)
	}
}

// storedArguments are the arguments of a method of a list that become elements: the first two of splice
// and the last two of fill are places.
func storedArguments(arguments []*shimast.Node, name string) []*shimast.Node {
	const placesOfSplice = 2

	switch {
	case name == spliceMethod && !slices.ContainsFunc(arguments[:min(placesOfSplice, len(arguments))], isSpread):
		return arguments[min(placesOfSplice, len(arguments)):]
	case name == fillMethod && len(arguments) > settings.EmptyLength && !isSpread(arguments[settings.FirstArgument]):
		return arguments[:singleArgument]
	default:
		return arguments
	}
}

// insertionBy is what a call of add or set puts into its object.
func insertionBy(call, object *shimast.Node, name string) *insertion {
	arguments := call.Arguments()
	inserted := &insertion{call: call, kept: object, value: nil, result: nil, isMap: name != addMethod}

	if len(arguments) == settings.EmptyLength || slices.ContainsFunc(arguments, isSpread) {
		return inserted
	}

	inserted.value = arguments[settings.FirstArgument]
	if name != getOrInsertComputedMethod && len(arguments) > settings.SecondArgument {
		inserted.result = arguments[settings.SecondArgument]
	}

	return inserted
}

// copiesInto reports whether an access names Object.assign, which copies the fields of its other
// arguments also when it writes into a new object.
func (found *structures) copiesInto(access *shimast.Node, name string) bool {
	return name == assignMethod && found.isLibraryObject(access.Expression(), objectTypeName)
}
