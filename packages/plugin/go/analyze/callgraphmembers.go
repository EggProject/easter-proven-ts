package analyze

import (
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// memberUse is a read or a write of a member: an accessor of the project runs in
// it.
type memberUse struct {
	site      *shimast.Node
	receivers *valueCell
	// into gets what is read, written is what is written, or nil.
	into    *valueCell
	written *valueCell
	seen    map[*entity]bool
	// found is set when the read is that of a hiddenMember, for no one place.
	found *hiddenMember
	name  string
	// named is false when the name is not known: then it can be every member.
	named bool
	// platform says that ECMAScript or the platform declares the member, so a value
	// from outside or from a package has the function of the library.
	platform bool
	// hidden says that the language or the library reads the member.
	hidden bool
}

func (*programFlow) newUse(site *shimast.Node, receivers, into *valueCell) *memberUse {
	return &memberUse{
		site: site, receivers: receivers, into: into, written: nil, name: "", named: false, platform: false,
		hidden: false, found: nil, seen: map[*entity]bool{},
	}
}

// access is a read of a member. Its value is what was written to the member of
// every entity that the object can hold, together with what the declaration of
// the member itself gives, for an object that comes from outside.
func (flow *programFlow) access(node *shimast.Node, into *valueCell) {
	if isAssigned(node) {
		return
	}

	use := flow.newUse(node, flow.objectOf(node), into)
	use.name, use.named = flow.accessedName(node)
	flow.declaredMember(node, use)
	flow.eachOrGroup(use.receivers, func(held *entity) { flow.read(held, use) })
}

// objectOf is what the object of an access can hold: for super the instances of
// the base class.
func (flow *programFlow) objectOf(node *shimast.Node) *valueCell { return flow.of(node.Expression()) }

// accessedName is the name that an access reads or writes, or false. A name that
// is computed is converted to a text.
func (flow *programFlow) accessedName(node *shimast.Node) (string, bool) {
	if node.Kind == shimast.KindPropertyAccessExpression {
		return flow.memberName(node.Name())
	}

	argument := node.AsElementAccessExpression().ArgumentExpression

	name, known := flow.keyName(argument)
	if !known {
		flow.convert(node, argument)
	}

	return name, known
}

// isAssigned reports whether an access is only written: the target of =, of a
// pattern or of a loop. The operators ++ and += read it too.
func isAssigned(node *shimast.Node) bool {
	if !isWriteTarget(node) {
		return false
	}

	switch parent := withOuter(node).Parent; parent.Kind {
	case shimast.KindBinaryExpression:
		return parent.AsBinaryExpression().OperatorToken.Kind == shimast.KindEqualsToken
	case shimast.KindPrefixUnaryExpression, shimast.KindPostfixUnaryExpression:
		return false
	default:
		return true
	}
}

// read gives the member of one entity to a use, and runs its accessor.
func (flow *programFlow) read(held *entity, use *memberUse) {
	if use.seen[held] {
		return
	}

	use.seen[held] = true

	if held.kind == groupEntity {
		flow.readGroup(held, use)

		return
	}

	flow.readWhole(held, use)

	accessors := held.getters
	if use.named {
		accessors = flow.member(held, getterPrefix+use.name)
		flow.move(flow.readable(held, use.name), use.into)
		flow.move(flow.readable(held, anyMember), use.into)
		flow.move(flow.writtenOutside(use.name), use.into)
	} else {
		flow.move(flow.everyReadable(held), use.into)
	}

	flow.useAccessors(accessors, use)
	flow.eachCopy(held, use)

	if !use.named || !held.declared[use.name] {
		flow.each(held.parents, func(parent *entity) { flow.read(parent, use) })
	}
}

// useAccessors runs the getters that a use finds, or gives them to what it looks for.
func (flow *programFlow) useAccessors(accessors *valueCell, use *memberUse) {
	if use.found != nil {
		flow.move(accessors, use.found.getters)

		return
	}

	flow.each(
		accessors,
		func(accessor *entity) { flow.runHidden(use.site, accessor, use.receivers, nil, use.into) },
	)
}

// eachCopy reads the entities whose members were copied to another one.
func (flow *programFlow) eachCopy(held *entity, use *memberUse) {
	if flow.standsForMany(held) && !use.hidden {
		flow.eachOrGroup(flow.grouped(held.copies), func(copied *entity) { flow.read(copied, use) })
	} else {
		flow.each(held.copies, func(copied *entity) { flow.read(copied, use) })
	}
}

// hiddenName is a member that the language or the library reads of an entity, such as
// toString of a value that it converts.
type hiddenName struct {
	owner *entity
	name  string
}

// hiddenMember is what such a read finds. It is the same at every place, so the
// entities that the owner copies and inherits from are read once.
type hiddenMember struct {
	values  *valueCell
	getters *valueCell
	// whole are the entities of which no member is known.
	whole *valueCell
}

// hiddenMember reads a member of an entity for every place where the language or the
// library reads it.
func (flow *programFlow) hiddenMember(owner *entity, name string) *hiddenMember {
	key := hiddenName{owner: owner, name: name}
	if found, isKnown := flow.hidden[key]; isKnown {
		return found
	}

	found := &hiddenMember{values: newCell(), getters: newCell(), whole: newCell()}
	flow.hidden[key] = found

	use := flow.newUse(owner.node, flow.only(owner), found.values)
	use.name, use.named, use.hidden, use.found = name, true, true, found
	flow.read(owner, use)

	return found
}

// readWhole gives an entity whose members are not known as the value of each of
// its members, and the elements of an object that the library made.
func (flow *programFlow) readWhole(held *entity, use *memberUse) {
	if use.name == ancestorMember {
		flow.undecideOnce(use.site, false, "the call graph does not follow "+ancestorMember)
	}

	switch {
	case use.leavesOpen(held):
		flow.put(use.found.whole, held)
	case held.kind == outsideEntity || held.kind == packageEntity:
		flow.readOutside(held, use)
	case held.kind == unknownEntity:
		flow.put(use.into, held)
	case held.kind == libraryEntity:
		flow.readLibrary(held, use)
	default:
		flow.partGiven(held, use)
	}

	flow.readMixed(held, use)
}

// leavesOpen reports whether each place that shares this read decides about an entity itself.
func (use *memberUse) leavesOpen(held *entity) bool {
	return use.found != nil && (held.kind == outsideEntity || held.kind == packageEntity ||
		held.kind == libraryEntity && !use.hidden)
}

// readOutside gives a member of a value from outside or of a package.
func (flow *programFlow) readOutside(held *entity, use *memberUse) {
	if !use.platform && (held.kind == outsideEntity || !flow.graph.analyzer.isPrimitive(use.site)) {
		flow.put(use.into, flow.partOf(held, use.memberName()))
	}
}

// readMixed gives the elements of an object that the library made, for any name.
func (flow *programFlow) readMixed(held *entity, use *memberUse) {
	if held.mixed && (held.named || !use.hidden) && !flow.readsMethod(held, use) {
		flow.move(flow.member(held, elementsName), use.into)
	}
}

// readLibrary reads a member of a value of the library. A member that the library
// declares comes from its declaration, and what the language itself reads, such as
// toString, is no code of the project. A computed name can be every member:
// Array[name] is not the function Array.
func (flow *programFlow) readLibrary(held *entity, use *memberUse) {
	switch {
	case !shimast.IsFunctionLike(held.node):
		flow.put(use.into, held)
	case !use.platform && !use.hidden:
		flow.put(use.into, flow.unknown)
	default:
	}
}

// write gives what is written to the member of one entity, and runs its setter.
// What is written to an object from outside can be read from every object of the
// project, because that object can be one of them.
func (flow *programFlow) write(held *entity, use *memberUse) {
	if use.seen[held] {
		return
	}

	use.seen[held] = true

	flow.each(use.written, func(value *entity) {
		// What another program or a package gives can replace a function of the library
		// too. Into its own objects it could write this itself.
		isGiven := value.kind == outsideEntity || value.kind == packageEntity
		if (!isGiven || held.kind == libraryEntity) && !flow.isHandler(use) && !flow.addsGlobal(held, use) {
			flow.refuseShared(use.site, held)
		}
	})

	name, accessors := anyMember, held.setters
	if use.named {
		name, accessors = use.name, flow.member(held, setterPrefix+use.name)
	}

	flow.move(use.written, flow.member(held, name))
	flow.runSetters(held, accessors, use)
}

// isHandler reports whether a written member of the platform is a handler of an
// event, such as onclick: writing it registers a listener.
func (flow *programFlow) isHandler(use *memberUse) bool {
	if !use.named || !strings.HasPrefix(use.name, "on") || use.site.Kind != shimast.KindPropertyAccessExpression {
		return false
	}

	symbol := flow.graph.analyzer.checker.GetSymbolAtLocation(use.site.Name())

	return symbol != nil && slices.ContainsFunc(symbol.Declarations(), func(declaration *shimast.Node) bool {
		return isPlatformFile(sourceFileOf(declaration))
	})
}

// refuseShared refuses a change of an object that code outside of the project
// uses too, or that is not known: the graph does not follow who reads it.
func (flow *programFlow) refuseShared(site *shimast.Node, held *entity) {
	if held.kind == libraryEntity || held.kind == packageEntity || held.kind == unknownEntity {
		flow.undecideOnce(site, false, "it changes an object of the library or of a package")
	}
}

// runSetters runs the setters of an entity and of the entities it inherits from.
func (flow *programFlow) runSetters(held *entity, accessors *valueCell, use *memberUse) {
	flow.each(accessors, func(accessor *entity) {
		flow.runHidden(use.site, accessor, use.receivers, []*valueCell{use.written}, flow.ignored)
	})

	if use.named && held.declared[use.name] {
		return
	}

	flow.each(held.parents, func(parent *entity) {
		if use.seen[parent] {
			return
		}

		use.seen[parent] = true
		inherited := parent.setters

		if use.named {
			inherited = flow.member(parent, setterPrefix+use.name)
		}

		flow.runSetters(parent, inherited, use)
	})
}

// undecideOnce records a place once.
func (flow *programFlow) undecideOnce(site *shimast.Node, waiting bool, reason string) {
	if step := (undecidedPlace{site: site, reason: reason}); !flow.graph.reasons[step] {
		flow.graph.undecide(site, waiting, reason)
	}
}

// declaredMember adds what the declaration of a member gives: the object can come
// from outside of the project, and then it is an object of the declared class or
// of a class that extends it.
func (flow *programFlow) declaredMember(node *shimast.Node, use *memberUse) {
	symbol := flow.accessedSymbol(node)
	if symbol == nil {
		return
	}

	for _, declaration := range symbol.Declarations() {
		switch {
		case isPlatformFile(sourceFileOf(declaration)):
			use.platform = true

			flow.libraryValue(node, declaration, use.into)
		case flow.isForeign(declaration):
			if !flow.graph.analyzer.isPrimitive(node) {
				flow.put(use.into, flow.foreign(declaration))
			}
		default:
			flow.move(flow.variable(symbol), use.into)
			flow.declaredIn(declaration, use)
		}
	}
}

// accessedSymbol is the member that an access names, or nil.
func (flow *programFlow) accessedSymbol(access *shimast.Node) *shimast.Symbol {
	checker := flow.graph.analyzer.checker

	name := access.Name()
	if access.Kind == shimast.KindElementAccessExpression {
		name = access.AsElementAccessExpression().ArgumentExpression
	}

	symbol := checker.GetSymbolAtLocation(name)
	if symbol == nil {
		return nil
	}

	return checker.SkipAlias(symbol)
}

// declaredIn adds a member that a declaration of the project describes, and what
// overrides it when the object can come from outside.
func (flow *programFlow) declaredIn(declaration *shimast.Node, use *memberUse) {
	flow.ownMember(declaration, use)

	class := declaration.Parent
	if !isClass(class) || declaration.Name() == nil {
		return
	}

	name, known := flow.memberName(declaration.Name())
	if !known {
		return
	}

	flow.each(use.receivers, func(held *entity) {
		if held.kind == outsideEntity {
			flow.overridden(class, name, use)
		}
	})
}

// overridden adds the members of a name of all classes that extend a class.
func (flow *programFlow) overridden(class *shimast.Node, name string, use *memberUse) {
	for _, subclass := range flow.subclasses[class] {
		flow.membersNamed(subclass, name, use)
		flow.overridden(subclass, name, use)
	}
}

// membersNamed adds the members of a class with a name.
func (flow *programFlow) membersNamed(class *shimast.Node, name string, use *memberUse) {
	for _, member := range class.Members() {
		if member.Name() == nil {
			continue
		}

		if own, known := flow.memberName(member.Name()); known && own == name {
			flow.ownMember(member, use)
		}
	}
}

// ownMember adds what one declaration of a member gives.
func (flow *programFlow) ownMember(declaration *shimast.Node, use *memberUse) {
	if declaration.Kind == shimast.KindSetAccessor {
		flow.ownSetter(declaration, use)

		return
	}

	if use.into == nil {
		return
	}

	switch declaration.Kind {
	case shimast.KindGetAccessor:
		if isCode(declaration) {
			flow.runHidden(use.site, flow.function(declaration).held, use.receivers, nil, use.into)
		}
	case shimast.KindPropertyDeclaration, shimast.KindPropertyAssignment:
		if declaration.Initializer() != nil {
			flow.move(flow.of(declaration.Initializer()), use.into)
		}
	default:
		flow.declaredValue(declaration, use.into)
	}
}

// ownSetter runs one declared setter for what is written.
func (flow *programFlow) ownSetter(declaration *shimast.Node, use *memberUse) {
	if isCode(declaration) && use.written != nil {
		flow.runHidden(
			use.site, flow.function(declaration).held, use.receivers, []*valueCell{use.written}, flow.ignored,
		)
	}
}

// assign gives a value to the target of an assignment: a name, a member or a
// pattern.
func (flow *programFlow) assign(target *shimast.Node, value *valueCell) {
	target = skipOuter(target)

	switch target.Kind {
	case shimast.KindIdentifier:
		if symbol := flow.graph.analyzer.checker.GetSymbolAtLocation(target); symbol != nil {
			flow.move(value, flow.variable(flow.graph.analyzer.checker.SkipAlias(symbol)))
		}
	case shimast.KindPropertyAccessExpression, shimast.KindElementAccessExpression:
		flow.assignMember(target, value)
	case shimast.KindBinaryExpression:
		// A pattern with a default value: [first = 1] = values.
		assignment := target.AsBinaryExpression()
		either := newCell()
		flow.move(value, either)
		flow.move(flow.of(assignment.Right), either)
		flow.assign(assignment.Left, either)
	case shimast.KindArrayLiteralExpression:
		flow.assignElements(target, value)
	case shimast.KindObjectLiteralExpression:
		flow.assignMembers(target, value)
	default:
		flow.undecideOnce(target, false, "the target of the assignment is not analysed")
	}
}

// assignMember writes a member of every entity that the object can hold.
func (flow *programFlow) assignMember(target *shimast.Node, value *valueCell) {
	use := flow.newUse(target, flow.objectOf(target), nil)
	use.written = value
	use.name, use.named = flow.accessedName(target)

	flow.each(use.receivers, func(held *entity) { flow.write(held, use) })
	flow.declaredSetter(target, use)
}

// declaredSetter runs the setter that the declaration of a written member names.
func (flow *programFlow) declaredSetter(target *shimast.Node, use *memberUse) {
	if target.Kind != shimast.KindPropertyAccessExpression {
		return
	}

	symbol := flow.graph.analyzer.checker.GetSymbolAtLocation(target.Name())
	if symbol == nil {
		return
	}

	for _, declaration := range symbol.Declarations() {
		if declaration.Kind == shimast.KindSetAccessor && flow.graph.analyzer.isProjectFile(sourceFileOf(declaration)) {
			flow.declaredIn(declaration, use)
		}
	}
}

// assignElements is [first, second] = value.
func (flow *programFlow) assignElements(target *shimast.Node, value *valueCell) {
	elements := flow.iterate(target, value)

	for _, element := range target.AsArrayLiteralExpression().Elements.Nodes {
		switch element.Kind {
		case shimast.KindOmittedExpression:
		case shimast.KindSpreadElement:
			list := newCell()
			flow.put(list, flow.listOf(element, elements))
			flow.assign(element.Expression(), list)
		default:
			flow.assign(element, elements)
		}
	}
}

// assignMembers is ({ name: target } = value).
func (flow *programFlow) assignMembers(target *shimast.Node, value *valueCell) {
	for _, property := range target.Properties() {
		switch property.Kind {
		case shimast.KindPropertyAssignment:
			flow.assign(property.Initializer(), flow.memberOf(property, property.Name(), value))
		case shimast.KindShorthandPropertyAssignment:
			flow.assignShorthand(property, value)
		default:
			flow.assign(property.Expression(), flow.copyOf(property, value))
		}
	}
}

// assignShorthand is ({ name } = value) and ({ name = initial } = value).
func (flow *programFlow) assignShorthand(property *shimast.Node, value *valueCell) {
	checker := flow.graph.analyzer.checker

	read := flow.memberOf(property, property.Name(), value)
	if initial := property.AsShorthandPropertyAssignment().ObjectAssignmentInitializer; initial != nil {
		flow.move(flow.of(initial), read)
	}

	if symbol := checker.GetShorthandAssignmentValueSymbol(property); symbol != nil {
		flow.move(read, flow.variable(checker.SkipAlias(symbol)))
	}
}

// memberOf reads a member of a value for a pattern.
func (flow *programFlow) memberOf(site, name *shimast.Node, value *valueCell) *valueCell {
	use := flow.newUse(site, value, newCell())
	use.name, use.named = flow.memberName(name)

	if !use.named {
		flow.convert(site, name.Expression())
	}

	flow.eachOrGroup(value, func(held *entity) { flow.read(held, use) })

	return use.into
}

// copyOf is a new object with the members of a value: { ...value }.
func (flow *programFlow) copyOf(node *shimast.Node, value *valueCell) *valueCell {
	copied, found := flow.made[node]
	if !found {
		copied = newEntity(objectEntity, node)
		flow.made[node] = copied
	}

	flow.copyMembers(node, copied, value)

	return flow.singleValue(copied)
}

// copyMembers gives the members of a value to an entity. The accessors of the
// value run, and what they give is a member of the copy.
func (flow *programFlow) copyMembers(site *shimast.Node, copied *entity, value *valueCell) {
	flow.move(value, copied.copies)
	flow.runGetters(site, value, flow.member(copied, anyMember))
}

// bind gives a value to the name or the pattern of a declaration.
func (flow *programFlow) bind(name *shimast.Node, value *valueCell) {
	switch name.Kind {
	case shimast.KindIdentifier:
		if symbol := flow.graph.analyzer.checker.GetSymbolAtLocation(name); symbol != nil {
			flow.move(value, flow.variable(symbol))
		}
	case shimast.KindArrayBindingPattern:
		flow.bindElements(name, value)
	default:
		flow.patterns[name] = value

		for _, element := range name.Elements() {
			flow.bindMember(element, value)
		}
	}
}

// bindElements binds the elements of an array pattern.
func (flow *programFlow) bindElements(pattern *shimast.Node, value *valueCell) {
	elements := flow.iterate(pattern.Parent, value)

	for _, element := range pattern.Elements() {
		if element.Kind == shimast.KindBindingElement && element.Name() != nil {
			flow.bindElement(element, elements)
		}
	}
}

// bindElement binds an element of an array pattern.
func (flow *programFlow) bindElement(element *shimast.Node, elements *valueCell) {
	value := newCell()

	if element.AsBindingElement().DotDotDotToken != nil {
		flow.put(value, flow.listOf(element, elements))
	} else {
		flow.move(elements, value)
	}

	if element.Initializer() != nil {
		flow.move(flow.of(element.Initializer()), value)
	}

	flow.bind(element.Name(), value)
}

// bindMember binds an element of an object pattern.
func (flow *programFlow) bindMember(element *shimast.Node, value *valueCell) {
	if element.AsBindingElement().DotDotDotToken != nil {
		flow.bind(element.Name(), flow.copyOf(element, value))

		return
	}

	name := element.AsBindingElement().PropertyName
	if name == nil {
		name = element.Name()
	}

	read := flow.memberOf(element, name, value)
	if element.Initializer() != nil {
		flow.move(flow.of(element.Initializer()), read)
	}

	flow.bind(element.Name(), read)
}

// nodeTypes is the folder of the types of Node.js.
const nodeTypes = "/node_modules/@types/node/"

// isPlatformFile reports whether a file declares ECMAScript or the platform: the
// library of TypeScript, or the types of Node.js.
func isPlatformFile(file *shimast.SourceFile) bool {
	return isStandardLibraryFile(file) ||
		file != nil && file.IsDeclarationFile && strings.Contains(string(file.FileName()), nodeTypes)
}

// singleValue is a cell of its own that holds one entity.
func (flow *programFlow) singleValue(held *entity) *valueCell {
	cell := newCell()
	flow.put(cell, held)

	return cell
}

// only is the cell that holds one entity and gets no other. All places share it, so
// that the same value goes to the same function once and not once for each place.
func (flow *programFlow) only(held *entity) *valueCell {
	if held.alone == nil {
		held.alone = flow.singleValue(held)
	}

	return held.alone
}

// noArguments are the arguments of a call without any.
func noArguments() []*valueCell { return make([]*valueCell, settings.EmptyLength) }
