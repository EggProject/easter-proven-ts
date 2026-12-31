package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// Here stands what a call or an assignment can write into a member: which function of the
// library runs (objectWriter), which object it writes into and under which name
// (writtenInto), and whether the value can be a function or a class (whenRun). Neither the
// name of a function nor the type of a value answers one of these questions alone:
// location.assign(url) writes no member, and { readonly name: string } is a type that every
// class has.

// objectWriter is the name of the function of Object or Reflect that a call runs, however
// the call is written, or "" for every other function, also one of the same name.
func (analyzer *Analyzer) objectWriter(call *shimast.Node) string {
	if name := analyzer.standardWriter(call); name != "" {
		return name
	}

	if callee := calleeOf(call); isCalledOnWriter(callee) {
		return writerName(callee)
	}

	return ""
}

// standardWriter is the name of the function of Object or Reflect that a call
// resolves to, or "" for any other one.
func (analyzer *Analyzer) standardWriter(call *shimast.Node) string {
	if !analyzer.declaredInStandardLibrary(call) {
		return ""
	}

	function := standardFunctionOf(analyzer.checker.GetResolvedSignature(call).Declaration())
	if function.owner != objectConstructor && function.owner != reflectNamespace {
		return ""
	}

	return function.name
}

// unseenName is the last name of the callee when the project does not show the function that
// runs: one of a package, one that is only declared, or a member of a value of the type any.
func (analyzer *Analyzer) unseenName(call *shimast.Node) string {
	if analyzer.declaredInStandardLibrary(call) ||
		analyzer.projectCallee(call) != nil && (!analyzer.runsUnseen(call) || analyzer.isTyped(call)) {
		return ""
	}

	return writerName(calleeOf(call))
}

// writtenMember is a member that an assignment or a function of the library writes.
type writtenMember struct {
	// object is the object that is written into, or nil when it is not known (knownObject).
	object *shimast.Node
	// into is the type of that object, or nil when any object can have it.
	into *shimchecker.Type
	name string
	// placed is set when the object can be one the library made.
	placed bool
	// written is set when the object is not proven to be one of the project.
	written bool
	// text is set when a name that is not known is no symbol.
	text bool
}

// writtenInto is the member of an object under a name, or under a key whose name is not
// known (anyName).
func (analyzer *Analyzer) writtenInto(object *shimast.Node, name string, key *shimast.Node) writtenMember {
	return writtenMember{
		name: name, object: analyzer.knownObject(object), into: analyzer.holderOfUnnamed(object),
		placed: analyzer.isPlacedIn(object), written: !analyzer.isOwnPlace(object),
		text: name == anyName && key != nil && analyzer.isText(key),
	}
}

// holding is a function in the place of the member.
func (target writtenMember) holding(member memberFunction) memberFunction {
	member.object, member.placed, member.written = target.object, target.placed, target.written

	return member
}

// called is a function that a call of the member runs. Under a name that is not known, it
// counts for an object that can have the type of this one.
func (target writtenMember) called(member memberFunction) memberFunction {
	if target.name == anyName {
		member.into, member.unnamed, member.text = target.into, true, target.text
	}

	return target.holding(member)
}

// knownObject is the object literal, the class or the namespace that an expression always
// stands for, or nil. It follows only names that nothing can write, so it holds before all
// files are read.
func (analyzer *Analyzer) knownObject(expression *shimast.Node) *shimast.Node {
	seen := map[*shimast.Node]bool{}

	for expression = skipOuter(expression); expression.Kind == shimast.KindIdentifier && !seen[expression]; {
		seen[expression] = true

		next := analyzer.onlyValue(expression)
		if next == nil {
			return nil
		}

		expression = skipOuter(next)
	}

	return analyzer.objectAt(expression)
}

// onlyValue is the declaration of an object that a name stands for, or the value of a
// constant, or nil for a name that a write can change.
func (analyzer *Analyzer) onlyValue(name *shimast.Node) *shimast.Node {
	symbol := analyzer.valueSymbol(name)

	declaration := declarationOf(symbol)
	if declaration == nil || namespaceRead(name, declaration) != nil {
		return nil
	}

	if analyzer.objectAt(declaration) != nil {
		return declaration
	}

	return constantInitializer(symbol)
}

// objectAt is the object that a literal or a declaration makes, or nil. All blocks of a
// namespace, and a class with the same name, are one object, which the first declaration of
// its value stands for.
func (analyzer *Analyzer) objectAt(node *shimast.Node) *shimast.Node {
	if node.Kind == shimast.KindObjectLiteralExpression {
		return node
	}

	if node.Kind != shimast.KindModuleDeclaration && !isClass(node) {
		return nil
	}

	return declarationOf(analyzer.symbolOf(node))
}

// canBeWrittenInto reports whether a function that the project writes into an object can
// stand in the one that a literal or a declaration makes: it is written into this one, or
// this one gets members of others.
func (analyzer *Analyzer) canBeWrittenInto(member memberFunction, holder *shimast.Node) bool {
	made := analyzer.objectAt(holder)

	return member.object == nil || made == nil || member.object == made ||
		analyzer.memberIndex().movesInto(member) || analyzer.takesMembers(made) ||
		member.isConcealed() && analyzer.getsConcealed(analyzer.typeOfObject(made), made)
}

// typeOfObject is the type of an object that a literal or a declaration makes.
func (analyzer *Analyzer) typeOfObject(made *shimast.Node) *shimchecker.Type {
	if symbol := analyzer.symbolOf(made); symbol != nil {
		return shimchecker.Checker_getTypeOfSymbol(analyzer.checker, symbol)
	}

	return analyzer.checker.GetTypeAtLocation(made)
}

// takesMembers reports whether an object has members of another one: a spread and
// export import low = Others.low copy them, and behind a deleted member stands the one of
// the base class or of the prototype.
func (analyzer *Analyzer) takesMembers(object *shimast.Node) bool {
	index := analyzer.memberIndex()

	takes, found := index.taking[object]
	if !found {
		takes = analyzer.findsTaken(object)
		index.taking[object] = takes
	}

	return takes
}

// findsTaken is takesMembers for an object that is looked at for the first time.
func (analyzer *Analyzer) findsTaken(object *shimast.Node) bool {
	if object.Kind == shimast.KindObjectLiteralExpression {
		return slices.ContainsFunc(object.Properties(), func(property *shimast.Node) bool {
			return property.Kind == shimast.KindSpreadAssignment || nameOfMember(property) == prototypeName
		})
	}

	symbol := analyzer.symbolOf(object)

	return isClass(object) && extendedBy(object) != nil ||
		symbol != nil && slices.ContainsFunc(symbol.Declarations(), exportsImport)
}

// exportsImport reports whether a block of a namespace gives a member of another one as its
// own: export import low = Others.low.
func exportsImport(block *shimast.Node) bool {
	return block.Kind == shimast.KindModuleDeclaration && block.Body() != nil &&
		block.Body().Kind == shimast.KindModuleBlock &&
		slices.ContainsFunc(block.Body().AsModuleBlock().Statements.Nodes, func(statement *shimast.Node) bool {
			return statement.Kind == shimast.KindImportEqualsDeclaration &&
				statement.ModifierFlags()&shimast.ModifierFlagsExport != noFlags
		})
}

// isInOther reports whether a function that is written under a name that is not known stands
// only in another object than the holder of the member that is called.
func (analyzer *Analyzer) isInOther(member memberFunction, name string, holder *shimast.Node) bool {
	return holder != nil && member.unnamed && !analyzer.canBeWrittenInto(member, holder) &&
		(member.isConcealed() || !analyzer.isCopied(name, holder))
}

// heldFunctions are the functions that a member of one object can run.
type heldFunctions struct {
	*namedFunctions

	// holder is that object, where the project writes inHolder into it under a name that is
	// not known, or nil.
	holder   *shimast.Node
	inHolder []memberFunction
	// apart is set when what is written into another object does not count.
	apart bool
}

// behindHolder leaves out of the functions behind a member what the project writes into
// another object than its holder, when both are known and the holder gets no members of
// others.
func (analyzer *Analyzer) behindHolder(
	behind *namedFunctions, name string, holder *shimast.Node,
) heldFunctions {
	if behind.elsewhere == nil || holder == nil || analyzer.takesMembers(holder) ||
		analyzer.isCopied(name, holder) || analyzer.getsConcealed(analyzer.typeOfObject(holder), holder) {
		return heldFunctions{namedFunctions: behind, holder: nil, inHolder: nil, apart: false}
	}

	held := heldFunctions{
		namedFunctions: behind.elsewhere, holder: nil, inHolder: behind.written[holder], apart: true,
	}
	if len(held.inHolder) > settings.EmptyLength {
		held.holder = holder
	}

	return held
}

// without leaves out of some functions those that behindHolder left out.
func (index *memberIndex) without(held heldFunctions, functions []memberFunction) []memberFunction {
	if !held.apart {
		return functions
	}

	return slices.DeleteFunc(slices.Clone(functions), index.isInKnownObject)
}

// whenRun does what follows from a value in a member that a call of the member can run.
// Under a known name every value can be such a function that is not written as another one:
// a type is no proof, because an assertion gives any type. A name that is not known stands
// for every member, so there a value whose type cannot be called counts only when a
// function of the project can have such a type (hidesFunctions). That is known when all
// files are read. A value that is not known is nil.
func (analyzer *Analyzer) whenRun(value *shimast.Node, name string, follows func()) {
	switch {
	case value == nil || !isLiteralValue(value) && (name != anyName || analyzer.holdsFunction(value)):
		follows()
	case !isLiteralValue(value):
		index := analyzer.effects.members
		index.concealed = append(index.concealed, concealedWrite{value: value, follows: follows})
	default:
	}
}

// concealedWrite is a write under a name that is not known of a value whose type cannot be
// called, and what follows when the value can be a function all the same.
type concealedWrite struct {
	value   *shimast.Node
	follows func()
}

// collectConcealed adds the writes of functions that their types hide.
func (analyzer *Analyzer) collectConcealed() {
	index := analyzer.effects.members

	for _, write := range index.concealed {
		if analyzer.canBeObject(write.value) && index.callsHidden() {
			write.follows()
		}
	}

	index.concealed = nil
}

// collectValue adds the function a member gets as its value.
func (analyzer *Analyzer) collectValue(target writtenMember, kind memberKind, value *shimast.Node) {
	analyzer.whenRun(value, target.name, func() {
		member := projectMember(analyzer.functionValue(value))
		member.uncallable = !analyzer.holdsFunction(value)

		analyzer.addWritten(target, kind, member)
	})
}

// addWritten adds a function that a function of the library puts into a
// member. What a getter gives runs when the member is called.
func (analyzer *Analyzer) addWritten(target writtenMember, kind memberKind, member memberFunction) {
	placed := target.holding(member)
	if kind == calledMember {
		placed = target.called(member)
	}

	analyzer.effects.members.add(target.name, kind, placed)

	if kind == getterMember && (member.declaration == nil || analyzer.givesFunction(member.declaration)) {
		analyzer.effects.members.add(target.name, calledMember, target.called(unknownMember()))
	}
}

// collectEntries adds what Object.fromEntries puts into the object that it makes.
func (analyzer *Analyzer) collectEntries(call *shimast.Node, entries []*shimast.Node) {
	concealed := !analyzer.holdsCallable(call)

	add := func() {
		member := unknownMember()
		member.into, member.unnamed = analyzer.checker.GetTypeAtLocation(call), true
		member.text, member.uncallable = analyzer.keysAreTexts(entries), concealed
		analyzer.effects.members.add(anyName, calledMember, member)
	}

	if !concealed {
		add()
	} else if analyzer.holdsObject(call) {
		index := analyzer.effects.members
		index.concealed = append(index.concealed, concealedWrite{value: call, follows: add})
	}
}

// holdsObject reports whether a value under a text of a dictionary can be an object: a
// number is no function, whatever its type hides.
func (analyzer *Analyzer) holdsObject(dictionary *shimast.Node) bool {
	indexed := shimchecker.Checker_getIndexInfosOfType(
		analyzer.checker, analyzer.checker.GetTypeAtLocation(dictionary))

	for _, values := range indexed {
		if analyzer.isObjectType(values.ValueType()) {
			return true
		}
	}

	return len(indexed) == settings.EmptyLength
}

// collectWrittenMember adds the function that an assignment puts in the place
// of a member: object.name = value, also in a pattern.
func (analyzer *Analyzer) collectWrittenMember(access *shimast.Node) {
	value, written := writtenValue(access)
	if !written {
		return
	}

	// The name is anyName when it is not known.
	name, known := analyzer.accessedName(access)
	analyzer.rebasesByMember(access.Expression(), name, value)

	switch {
	case name == prototypeName, !known && analyzer.isPosition(access):
	default:
		analyzer.collectAssignedValue(access, value, name)
	}
}

// collectAssignedValue adds the function that a member gets under a name, or under
// anyName; a value that is not known is nil.
func (analyzer *Analyzer) collectAssignedValue(access, value *shimast.Node, name string) {
	var key *shimast.Node
	if access.Kind == shimast.KindElementAccessExpression {
		key = access.AsElementAccessExpression().ArgumentExpression
	}

	member, source := unknownMember(), access

	if value != nil {
		member.declaration = analyzer.functionValue(value)
		source = value
	}

	object := access.Expression()
	target := analyzer.writtenInto(object, name, key)
	member.uncallable = !analyzer.holdsFunction(source)
	member.into, member.unnamed, member.text = target.into, name == anyName, target.text
	member = target.holding(member)

	analyzer.whenRun(source, name, func() {
		if member.unnamed {
			analyzer.addToEveryName(analyzer.checker.GetTypeAtLocation(object), member)
		} else {
			analyzer.effects.members.add(name, calledMember, member)
		}
	})
}
