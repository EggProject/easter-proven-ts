package analyze

import (
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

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
	// inherited are the entities whose setters the write has looked at.
	inherited map[*entity]bool
	// found is set when the read is that of a hiddenMember, for no one place.
	found *hiddenMember
	name  string
	// objects are the types of the object, or nil when they are not known.
	objects []*shimchecker.Type
	// place is what the read of a group takes over from the places that share it.
	place readingPlace
	// named is false when the name is not known: then it can be every member.
	named bool
	// platform says that ECMAScript or the platform declares the member, so a value
	// from outside or from a package has the function of the library.
	platform bool
	// method says that this declaration is a method in the list of the functions that end.
	method bool
	// hidden says that the language or the library reads the member.
	hidden bool
	// readsInherited says that the use has read what the values from outside inherit.
	readsInherited bool
}

// readingPlace is what the syntax and the type of a place say about its read of a member.
type readingPlace struct {
	// accessed is the name behind the dot of an access, or empty.
	accessed string
	// isPrimitive says that the type of the member is a primitive one.
	isPrimitive bool
	// isHidden says that the language or the library reads the member.
	isHidden bool
}

func (*programFlow) newUse(site *shimast.Node, receivers, into *valueCell) *memberUse {
	return &memberUse{
		site: site, receivers: receivers, into: into, written: nil, name: "", named: false, platform: false,
		method: false, hidden: false, readsInherited: false, found: nil, objects: nil,
		seen: map[*entity]bool{}, inherited: map[*entity]bool{},
		place: readingPlace{accessed: "", isPrimitive: false, isHidden: false},
	}
}

// access is a read of a member.
func (flow *programFlow) access(node *shimast.Node, into *valueCell) {
	if isAssigned(node) {
		return
	}

	use := flow.useOf(node, into)
	flow.reach(use, flow.accessedSymbol(node))

	if node.Expression().Kind == shimast.KindSuperKeyword && callOf(node) == nil {
		flow.accessBase(node, use)
	}
}

// accessBase gives a read such as super.flags what the accessor of the library runs of this. A call of
// super.method() is judged where it runs (runBySuper).
func (flow *programFlow) accessBase(node *shimast.Node, use *memberUse) {
	class := classAround(node)
	if class != nil && flow.inheritsGetter(class, use.name, map[*shimast.Node]bool{}) {
		return
	}

	this := newCell()
	flow.thisValue(node, this)
	flow.each(this, func(held *entity) { flow.runRead(held, use) })
}

// useOf is the read or the write of an access.
func (flow *programFlow) useOf(node *shimast.Node, into *valueCell) *memberUse {
	use := flow.newUse(node, flow.objectOf(node), into)
	use.name, use.named = flow.accessedName(node)
	use.objects = flow.statedTypes(node.Expression())

	return use
}

// reach finds a member for a read or a write, whatever its syntax is. The value of a read is
// what was written to the member of every entity that the object can hold, together with what
// the declaration of the member itself gives, for an object that comes from outside.
func (flow *programFlow) reach(use *memberUse, symbol *shimast.Symbol) {
	flow.declaredMember(symbol, use)

	if use.written == nil {
		flow.readEach(use)
	} else {
		flow.each(use.receivers, func(held *entity) { flow.write(held, use) })
	}

	flow.eachStanding(use.receivers, use.objects, use.name, func(held *entity) {
		switch {
		case use.written != nil:
			flow.each(flow.settersOf(held, use.name), func(owner *entity) { flow.runSetters(owner, use) })
		case held.kind == groupEntity:
			flow.readStanding(held, use)
		default:
			flow.read(held, use)
		}
	})
}

// readEach reads a member of every entity that the object can hold.
func (flow *programFlow) readEach(use *memberUse) {
	if use.name == ancestorMember {
		// Also of a text or a number, for which no entity stands: its prototype is the one of every text.
		flow.undecideOnce(use.site, false, "the call graph does not follow "+ancestorMember)
	}

	read := func(held *entity) { flow.read(held, use) }

	if use.named && use.name != ancestorMember {
		flow.eachSettled(use.receivers, read)
	} else {
		flow.eachOrGroup(use.receivers, read)
	}
}

// readStanding is readGroup for a group of classes that a value from outside can be. The place
// gets the methods as one group, because a call of it runs all of them in the same way.
func (flow *programFlow) readStanding(group *entity, use *memberUse) {
	if !use.named || use.found != nil {
		flow.read(group, use)

		return
	}

	view := flow.groupView(group, use)

	flow.each(view.whole, func(held *entity) { flow.readWhole(held, use) })

	flow.each(view.getters, func(getter *entity) {
		flow.runHidden(use.site, getter, use.receivers, nil, use.into)
	})

	methods := flow.groupOf(view.values)
	methods.runsTogether = true

	flow.eachOrGroup(flow.grouped(view.values), func(held *entity) { flow.put(use.into, held) })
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

	if held.kind == groupEntity {
		use.seen[held] = true
		flow.readGroup(held, use)

		return
	}

	flow.readOwn(held, use)
	flow.eachCopy(held, use)
}

// readOwn is read without the entities whose members were copied to this one.
func (flow *programFlow) readOwn(held *entity, use *memberUse) {
	if use.seen[held] {
		return
	}

	use.seen[held] = true

	flow.readWhole(held, use)
	flow.readWritten(held, use)

	for _, accessors := range flow.accessorsNamed(held, held.getters, getterPrefix, use) {
		flow.useAccessors(accessors, use)
	}

	inherited := flow.inheritedBy(held, use)
	if inherited == held.parents {
		flow.readRunning(held, use)
	}

	if held.origin != nil {
		flow.readInherited(use)
	} else {
		flow.readParents(held, inherited, use)
	}
}

// readParents reads the entities from which one of the program inherits.
func (flow *programFlow) readParents(held *entity, parents *valueCell, use *memberUse) {
	if !isClassEntity(held) {
		// Many objects inherit from the same many ones: result[order.name] = order can write __proto__.
		flow.eachSettled(parents, func(parent *entity) { flow.read(parent, use) })

		return
	}

	flow.each(parents, func(parent *entity) {
		if !flow.lacksMember(parent, use) {
			flow.read(parent, use)
		}
	})
}

// readWritten gives a use what the program and other code write to the member of an entity.
func (flow *programFlow) readWritten(held *entity, use *memberUse) {
	if use.named {
		flow.move(flow.readable(held, use.name), use.into)
		flow.move(flow.readable(held, anyMember), use.into)

		// The view of a value from outside has this already.
		if held.origin == nil {
			flow.move(flow.writtenOutside(use.name), use.into)
		}
	} else {
		flow.move(flow.everyReadable(held), use.into)
	}
}

// readInherited reads the parents and the copies of a value from outside: all of these have the same ones, so
// a use reads them once.
func (flow *programFlow) readInherited(use *memberUse) {
	if use.readsInherited {
		return
	}

	use.readsInherited = true

	flow.each(flow.given.inherited, func(relative *entity) { flow.read(relative, use) })
}

// isClassEntity reports whether an entity is a class of the project or one of its objects.
func isClassEntity(held *entity) bool { return held.node != nil && isClass(held.node) }

// lacksMember reports whether a class of the library, which a class of the project extends, has no member
// with the name that a use reads: then the member is one of the project, such as an abstract method.
func (flow *programFlow) lacksMember(library *entity, use *memberUse) bool {
	if library.kind != libraryEntity || library.node.Kind != shimast.KindConstructSignature ||
		library.node.Type() == nil || flow.readingPlaceOf(use).accessed != use.name {
		return false
	}

	checker := flow.graph.analyzer.checker

	return all([]*shimast.Node{library.node.Type(), library.node.Parent}, func(declared *shimast.Node) bool {
		known := checker.GetTypeAtLocation(declared)

		return known != nil && known.Flags()&shimchecker.TypeFlagsObject != noFlags &&
			checker.GetPropertyOfType(known, use.name) == nil
	})
}

// accessorsNamed are the cells of the accessors that a use can run: those with its name and
// those whose name is not known, or every one when its own name is not known.
func (flow *programFlow) accessorsNamed(
	held *entity, every *valueCell, prefix string, use *memberUse,
) []*valueCell {
	if !use.named {
		return []*valueCell{every}
	}

	if flow.given != nil {
		return []*valueCell{flow.accessorsAt(held, prefix, use.name)}
	}

	return []*valueCell{flow.member(held, prefix+use.name), flow.member(held, prefix+anyMember)}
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
	switch {
	case held.origin != nil:
		// readInherited has read them.
	case flow.standsForMany(held) && !use.hidden:
		flow.eachOrGroup(flow.grouped(held.copies), func(copied *entity) { flow.read(copied, use) })
	case flow.given == nil:
		flow.eachSettled(flow.copiedBy(held), func(copied *entity) { flow.readCopied(copied, use) })
	default:
		flow.each(held.copies, func(copied *entity) { flow.read(copied, use) })
	}
}

// readCopied reads one of the entities of copiedBy, or a group of them: all objects that copy the same
// many ones find the same in these.
func (flow *programFlow) readCopied(copied *entity, use *memberUse) {
	if copied.kind == groupEntity {
		flow.read(copied, use)
	} else {
		flow.readOwn(copied, use)
	}
}

// copiedBy holds the entities whose members an entity has through copies, and through copies of
// copies, for one entity or for all of a group. When Object.assign can write to every object, each
// one is a copy of each other one: without this cell, a read walked every pair of them, and there is a
// read for each object.
func (flow *programFlow) copiedBy(held *entity) *valueCell {
	copied, found := flow.groups.copied[held]
	if !found {
		copied = newCell()
		flow.groups.copied[held] = copied

		copies := held.held.cell
		if held.kind != groupEntity {
			copies = flow.withoutGroups(held.copies)
		}

		flow.eachSettled(copies, func(inner *entity) {
			if inner.kind != groupEntity {
				flow.put(copied, inner)
			}

			flow.move(flow.copiedBy(inner), copied)
		})
	}

	return copied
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

// readsPrimitive reports whether a place reads a number, a text or a boolean. An element reads the
// function that makes it, also where the element itself is a text.
func (flow *programFlow) readsPrimitive(use *memberUse) bool {
	return flow.graph.analyzer.isPrimitive(use.site) && !isJSX(use.site)
}

// readOutside gives a member of a value from outside or of a package.
func (flow *programFlow) readOutside(held *entity, use *memberUse) {
	if !use.platform && (held.kind == outsideEntity || !flow.readsPrimitive(use)) {
		flow.put(use.into, flow.partOf(held, use.memberName()))
	}
}

// readMixed gives the elements of an object that the library made, for any name. Such an object
// can hold itself, but not as a text or a number of a member that the library made: what the
// project writes there under a name stands in the member with this name.
func (flow *programFlow) readMixed(held *entity, use *memberUse) {
	if !held.mixed || !held.named && use.hidden || flow.readsMethod(held, use) {
		return
	}

	elements := flow.member(held, elementsName)
	if !use.named || !flow.readingPlaceOf(use).isPrimitive {
		flow.move(elements, use.into)

		return
	}

	flow.move(flow.elementsBeside(held, elements), use.into)
}

// elementsBeside are the elements of an entity without itself. All reads share them: with a look at each
// element in every read, this was a third of the work for 1,000 files.
func (flow *programFlow) elementsBeside(held *entity, elements *valueCell) *valueCell {
	beside, found := flow.groups.beside[held]
	if !found {
		beside = newCell()
		flow.groups.beside[held] = beside
		flow.eachOrGroup(elements, func(element *entity) {
			if element != held {
				flow.put(beside, element)
			}
		})
	}

	return beside
}

// readingPlaceOf is what the place of a read says, or what the places that share the read say.
func (flow *programFlow) readingPlaceOf(use *memberUse) readingPlace {
	if use.site == nil {
		return use.place
	}

	place := readingPlace{
		isPrimitive: (isMemberAccess(use.site) || use.site.Kind == shimast.KindBindingElement) &&
			flow.graph.analyzer.isPrimitive(use.site),
		accessed: "", isHidden: use.hidden,
	}
	if use.site.Kind == shimast.KindPropertyAccessExpression {
		place.accessed = use.site.Name().Text()
	}

	return place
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

	flow.writeListener(held, use)
	flow.each(use.written, func(value *entity) { flow.refuseWritten(held, value, use) })

	if use.name == ancestorMember {
		flow.replaceParent(use.site, held, use.written)
	} else if !use.named && !flow.writesList(use.site) {
		// The name can be __proto__ too.
		flow.move(use.written, held.parents)
	}

	name := anyMember
	if use.named {
		name = use.name
	}

	flow.move(use.written, flow.member(held, name))
	flow.runSetters(held, use)
}

// writesList reports whether an assignment writes a list by its type. As a prototype it brings
// no code of the program, only its elements under numbers.
func (flow *programFlow) writesList(site *shimast.Node) bool {
	return isMemberAccess(site) && flow.graph.analyzer.isArrayLikeNode(site)
}

// refuseWritten refuses a value that is written to an object of other code. What another
// program or a package gives can replace a function of the library too. Into its own objects
// it could write this itself.
func (flow *programFlow) refuseWritten(held, value *entity, use *memberUse) {
	isGiven := value.kind == outsideEntity || value.kind == packageEntity
	if (!isGiven || held.kind == libraryEntity) && !flow.isHandler(use) && !flow.setsField(use) &&
		!flow.addsGlobal(held, use) {
		flow.refuseShared(use.site, held)
	}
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
func (flow *programFlow) runSetters(held *entity, use *memberUse) {
	flow.eachSetter(held, use, func(accessor *entity) {
		flow.runHidden(use.site, accessor, use.receivers, []*valueCell{use.written}, flow.ignored)
	})
}

// eachSetter tells watch of the setters that a write to an entity runs.
func (flow *programFlow) eachSetter(held *entity, use *memberUse, watch func(accessor *entity)) {
	if use.inherited[held] {
		return
	}

	use.inherited[held] = true

	for _, accessors := range flow.accessorsNamed(held, held.setters, setterPrefix, use) {
		flow.each(accessors, watch)
	}

	flow.each(flow.inheritedBy(held, use), func(parent *entity) { flow.eachSetter(parent, use, watch) })
}

// settersOf are the entities that have a setter with a name, in one entity or in a group.
func (flow *programFlow) settersOf(group *entity, name string) *valueCell {
	if group.kind != groupEntity {
		return flow.only(group)
	}

	key := viewName{
		hiddenName: hiddenName{owner: group, name: setterPrefix + name},
		place:      readingPlace{accessed: "", isPrimitive: false, isHidden: false},
	}
	if view, found := flow.groups.views[key]; found {
		return view.whole
	}

	view := &hiddenMember{values: newCell(), getters: newCell(), whole: newCell()}
	flow.groups.views[key] = view

	flow.each(group.held.cell, func(held *entity) {
		use := flow.newUse(nil, newCell(), nil)
		use.name, use.named = name, true
		flow.eachSetter(held, use, func(*entity) { flow.put(view.whole, held) })
	})

	return view.whole
}

// inheritedBy are the entities that a use reaches behind an entity: those from which it
// inherits, or none when it has a member of its own that nothing deletes.
func (*programFlow) inheritedBy(held *entity, use *memberUse) *valueCell {
	if use.named && held.declared[use.name] {
		return held.uncovered
	}

	return held.parents
}

// runByMethod are the members that a method of the library runs or reads of its own object,
// by the name of the method. An iterator is disposed of by its member return
// (https://tc39.es/ecma262/multipage/control-abstraction-objects.html#sec-iterator.prototype-%symbol.dispose%).
func runByMethod(name string) []string {
	switch name {
	case toStringMember:
		return []string{"join", "name", "message", "source", "flags"}
	case toJSONMember:
		return []string{isoStringMethod}
	case "catch", "finally":
		return []string{thenMethod}
	case testMethod:
		return []string{execMethod}
	case symbolMember("dispose"), symbolMember(asyncDisposeName):
		return []string{returnMember}
	case flagsName:
		return strings.Fields("hasIndices global ignoreCase multiline dotAll unicode unicodeSets sticky")
	default:
		return nil
	}
}

// readRunning gives a read of a method of the library also the members of the project that
// this method runs, so that a call of the method runs them: toString of a list runs its join
// (https://tc39.es/ecma262/multipage/indexed-collections.html#sec-array.prototype.tostring), and the
// flags of a regular expression are put together out of a member for each one
// (https://tc39.es/ecma262/multipage/text-processing.html#sec-get-regexp.prototype.flags).
func (flow *programFlow) readRunning(held *entity, use *memberUse) {
	if use.named && !flow.hidesGetter(held.node, use.name, map[*shimast.Node]bool{}) {
		flow.runRead(held, use)
	}
}

// hidesGetter reports whether a class, or one of the project that it extends, has a getter with a name: then
// no object of the class reads the one of the library.
func (flow *programFlow) hidesGetter(class *shimast.Node, name string, seen map[*shimast.Node]bool) bool {
	if class == nil || !isClass(class) || seen[class] {
		return false
	}

	seen[class] = true

	return slices.ContainsFunc(class.Members(), func(member *shimast.Node) bool {
		return member.Kind == shimast.KindGetAccessor && !isStaticMember(member) && flow.isNamed(member, name)
	}) || flow.inheritsGetter(class, name, seen)
}

// isNamed reports whether a member of a class has a name for certain.
func (flow *programFlow) isNamed(member *shimast.Node, name string) bool {
	written, isKnown := flow.memberName(member.Name())

	return isKnown && written == name
}

// inheritsGetter is hidesGetter for the class that a class extends.
func (flow *programFlow) inheritsGetter(class *shimast.Node, name string, seen map[*shimast.Node]bool) bool {
	base := baseExpression(class)
	if base == nil {
		return false
	}

	declarations := flow.declarationsOf(skipOuter(base))

	return len(declarations) > settings.EmptyLength && all(declarations, func(declaration *shimast.Node) bool {
		return flow.hidesGetter(declaration, name, seen)
	})
}

// runRead is readRunning for a member that the library gives.
func (flow *programFlow) runRead(held *entity, use *memberUse) {
	if !use.named || !flow.hasLibraryMethods(held) {
		return
	}

	for _, name := range runByMethod(use.name) {
		running := *use
		running.name, running.seen = name, map[*entity]bool{}
		flow.read(held, &running)
	}
}

// hasLibraryMethods reports whether an entity is an object with the methods of a class of the
// library: the library made it, or its class extends such a class.
func (flow *programFlow) hasLibraryMethods(held *entity) bool {
	if held.kind != objectEntity || held.node == nil {
		return false
	}

	switch held.node.Kind {
	case shimast.KindArrayLiteralExpression, shimast.KindCallExpression, shimast.KindNewExpression,
		shimast.KindRegularExpressionLiteral:
		return true
	default:
		return isClass(held.node) && flow.extendsLibrary(held.node, map[*shimast.Node]bool{})
	}
}

// undecideOnce records a place once.
func (flow *programFlow) undecideOnce(site *shimast.Node, waiting bool, reason string) {
	if step := (undecidedPlace{site: site, reason: reason}); !flow.graph.reasons[step] {
		flow.graph.undecide(site, waiting, reason)
	}
}

// declaredMember adds what the declaration of a member gives. A member of a module or a
// namespace is a variable, which its own code reads by its name.
func (flow *programFlow) declaredMember(symbol *shimast.Symbol, use *memberUse) {
	if use.written != nil {
		flow.writeDeclared(symbol, use)
	}

	if symbol == nil {
		return
	}

	for _, declaration := range symbol.Declarations() {
		isPlatform := isPlatformFile(sourceFileOf(declaration))
		use.platform = use.platform || isPlatform
		use.method = use.method || flow.isListedMethod(declaration)

		if use.written == nil {
			flow.readDeclared(symbol, declaration, use)
		}
	}
}

// isListedMethod reports whether a declaration of the library is a method, which stands on a
// prototype, of a function that ends. A member such as resolve of Promise.withResolvers is a
// value of its object.
func (flow *programFlow) isListedMethod(declaration *shimast.Node) bool {
	isMethod := declaration.Kind == shimast.KindMethodSignature || declaration.Kind == shimast.KindMethodDeclaration
	if !isMethod || !isPlatformFile(sourceFileOf(declaration)) {
		return false
	}

	_, isListed := flow.ending[listedName(libraryName(declaration))]

	return isListed
}

// writeDeclared gives a write to the variable of a module, or to a member that the platform
// makes a text or a number of.
func (flow *programFlow) writeDeclared(symbol *shimast.Symbol, use *memberUse) {
	flow.writePage(symbol, use)

	if symbol == nil {
		return
	}

	if symbol.Flags()&shimast.SymbolFlagsVariable != noFlags {
		flow.move(use.written, flow.variable(symbol))
	}

	isPlatform := slices.ContainsFunc(symbol.Declarations(), func(declaration *shimast.Node) bool {
		return isPlatformFile(sourceFileOf(declaration))
	})
	if isPlatform && isPrimitiveType(flow.graph.analyzer.checker.GetTypeOfSymbol(symbol)) {
		flow.convertValue(use.site, use.written)
	}
}

// readDeclared gives a read what one declaration of the member gives.
func (flow *programFlow) readDeclared(symbol *shimast.Symbol, declaration *shimast.Node, use *memberUse) {
	switch {
	case isPlatformFile(sourceFileOf(declaration)):
		flow.libraryMember(use, symbol, declaration)
	case !flow.isForeign(declaration):
		flow.move(flow.variable(symbol), use.into)
		flow.ownMember(declaration, use)

		// Only a class that extends the one with an abstract member has its code, and that class
		// can stand in other code.
		if flow.isWritable(declaration) || declaration.ModifierFlags()&shimast.ModifierFlagsAbstract != noFlags {
			flow.put(use.into, flow.outside)
		}
	case !flow.readsPrimitive(use):
		flow.put(use.into, flow.foreign(declaration))
	default:
	}
}

// isWritable reports whether code outside of the project can write a member: a field that is
// neither private nor readonly, of a class that a file exports, also under another class.
func (flow *programFlow) isWritable(declaration *shimast.Node) bool {
	const closed = shimast.ModifierFlagsNonPublicAccessibilityModifier | shimast.ModifierFlagsReadonly

	if declaration.Kind != shimast.KindPropertyDeclaration || declaration.ModifierFlags()&closed != noFlags ||
		declaration.Name().Kind == shimast.KindPrivateIdentifier {
		return false
	}

	classes := flow.withDescendants([]*shimast.Node{declaration.Parent})

	return slices.ContainsFunc(classes, func(class *shimast.Node) bool {
		return class.ModifierFlags()&shimast.ModifierFlagsExport != noFlags
	})
}

// libraryMember is libraryValue for the member that a use reads.
func (flow *programFlow) libraryMember(use *memberUse, symbol *shimast.Symbol, declaration *shimast.Node) {
	if isMemberAccess(use.site) {
		flow.libraryValue(use.site, declaration, use.into)
	} else {
		flow.libraryTyped(flow.graph.analyzer.checker.GetTypeOfSymbol(symbol), declaration, use.into)
	}
}

// accessedSymbol is the member that an access names, or nil. The symbol of a key such as name
// in box[name] is the one of the key, so the member is looked for in the type of the object.
func (flow *programFlow) accessedSymbol(access *shimast.Node) *shimast.Symbol {
	checker := flow.graph.analyzer.checker
	if access.Kind != shimast.KindElementAccessExpression {
		return flow.graph.analyzer.withoutAlias(checker.GetSymbolAtLocation(access.Name()))
	}

	argument := access.AsElementAccessExpression().ArgumentExpression
	if isWrittenText(argument) || argument.Kind == shimast.KindNumericLiteral {
		return flow.graph.analyzer.withoutAlias(checker.GetSymbolAtLocation(argument))
	}

	name, isKnown := flow.keyName(argument)
	if !isKnown {
		return nil
	}

	return flow.memberOfType(checker.GetTypeAtLocation(access.Expression()), name)
}

// memberOfType is the member of a type with a name of the graph, or nil.
func (flow *programFlow) memberOfType(current *shimchecker.Type, name string) *shimast.Symbol {
	checker := flow.graph.analyzer.checker

	if known, isSymbol := strings.CutPrefix(name, symbolPrefix); isSymbol {
		name = shimchecker.Checker_getPropertyNameForKnownSymbolName(checker, strings.TrimSuffix(known, symbolSuffix))
	}

	for _, constituent := range flow.graph.analyzer.constituentsOf(current) {
		if symbol := checker.GetPropertyOfType(constituent, name); symbol != nil {
			return flow.graph.analyzer.withoutAlias(symbol)
		}
	}

	return nil
}

// ownMember adds what one declaration of a member gives to a read.
func (flow *programFlow) ownMember(declaration *shimast.Node, use *memberUse) {
	switch declaration.Kind {
	case shimast.KindSetAccessor:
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
	use := flow.useOf(target, nil)
	use.written = value
	flow.refuseSymbol(target, use.name)
	flow.reach(use, flow.accessedSymbol(target))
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
	object := flow.typeOfPattern(site.Parent)
	use.objects = []*shimchecker.Type{object}

	if !use.named {
		flow.convert(site, name.Expression())
	}

	flow.reach(use, flow.memberOfType(object, use.name))

	return use.into
}

// typeOfPattern is the type of the value that a pattern takes apart.
func (flow *programFlow) typeOfPattern(pattern *shimast.Node) *shimchecker.Type {
	checker := flow.graph.analyzer.checker
	if pattern.Kind == shimast.KindObjectLiteralExpression || pattern.Kind == shimast.KindArrayLiteralExpression {
		return checker.GetTypeOfAssignmentPattern(pattern)
	}

	return checker.GetTypeAtLocation(pattern)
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
		for _, symbol := range flow.symbolsOf(name) {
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

// symbolsOf are the variables that a name declares. A parameter that declares a field has two
// symbols: the field, and the variable that the constructor reads.
func (flow *programFlow) symbolsOf(name *shimast.Node) []*shimast.Symbol {
	var symbols []*shimast.Symbol

	if symbol := flow.graph.analyzer.checker.GetSymbolAtLocation(name); symbol != nil {
		symbols = append(symbols, symbol)
	}

	if isParameterProperty(name.Parent) {
		variable := name.Parent.Parent.Locals().Get(name.Text())
		if variable != nil && !slices.Contains(symbols, variable) {
			symbols = append(symbols, variable)
		}
	}

	return symbols
}

// bindElements binds the elements of an array pattern.
func (flow *programFlow) bindElements(pattern *shimast.Node, value *valueCell) {
	typed := typedCell(pattern)
	flow.move(value, typed)
	elements := flow.iterate(pattern.Parent, typed)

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
