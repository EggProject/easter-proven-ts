package analyze

import (
	"cmp"
	"maps"
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// Object.defineProperty, Reflect.set and the functions like them write a field, as object.name =
// value does: the value has the same obligations. What they write is not always known, and then a
// field with a condition is not proven.

// writableMember is the member of a description that asks for a field with a value.
const writableMember = "writable"

// definition is one call of such a function.
type definition struct {
	prover *prover
	node   *shimast.Node
	// target is the object that is written, and object its value.
	target *shimast.Node
	object value
	// isOpen is set when a write is not known, so that one message says so.
	isOpen bool
}

// writtenNames are the names that a call can write. text shows them in a message.
type writtenNames struct {
	names nameSet
	text  string
}

// describedValue is a value that the call writes, with its type, or nil when that is not known.
type describedValue struct {
	current *shimchecker.Type
	value   value
}

func notKnown() *describedValue { return &describedValue{current: nil, value: unknownValue()} }

// definesValues records the obligations of what a function of the library writes into objects.
// Object.assign is no part of it (https://github.com/EggProject/easter-proven-ts/issues/42).
func (prover *prover) definesValues(node *shimast.Node, function standardFunction, arguments []value) {
	if function.name == assignMethod || len(arguments) == settings.EmptyLength {
		return
	}

	hasSpread := slices.ContainsFunc(node.Arguments(), isSpread)

	for _, target := range writtenArguments(function, node.Arguments()).targets {
		current := &definition{
			prover: prover, node: node, target: spreadValue(target),
			object: arguments[slices.Index(node.Arguments(), target)], isOpen: false,
		}

		switch {
		case hasSpread:
			current.obligateNames(current.anyName(), notKnown())
		case len(arguments) <= settings.SecondArgument:
		case function.name == setterOfPrototype:
			current.inherits(current.argument(arguments, settings.SecondArgument))
		case function.name == definePropertiesMethod:
			current.definesAll(current.argument(arguments, settings.SecondArgument))
		default:
			current.writesNamed(function, current.argument(arguments, thirdArgument))
		}
	}
}

// argument is an argument of the call.
func (current *definition) argument(arguments []value, position int) *describedValue {
	if position >= len(arguments) {
		return notKnown()
	}

	return &describedValue{
		current: current.prover.analyzer.checker.GetTypeAtLocation(current.node.Arguments()[position]),
		value:   arguments[position],
	}
}

// anyName stands for every name of the object.
func (current *definition) anyName() writtenNames {
	return writtenNames{text: current.memberText(""), names: nil}
}

// memberText shows a member of the object in a message, or any one without a name.
func (current *definition) memberText(name string) string {
	text := nodeText(current.prover.file, current.target)
	if name == "" {
		return text + anyElementPath
	}

	return text + "." + name
}

// writesNamed is a call that gets the name of the member as its second argument.
func (current *definition) writesNamed(function standardFunction, given *describedValue) {
	prover, key := current.prover, current.node.Arguments()[settings.SecondArgument]
	names, _ := prover.analyzer.namesOfKey(key)
	written := writtenNames{
		names: names, text: nodeText(prover.file, current.target) + "[" + nodeText(prover.file, key) + "]",
	}

	switch function.name {
	case deletePropertyMethod:
		current.removes(written)
	case definePropertyMethod:
		current.describes(written, given)
	default:
		current.obligateNames(written, given)
	}
}

// describes writes what a description holds
// (https://tc39.es/ecma262/multipage/ordinary-and-exotic-objects-behaviours.html, clause
// sec-validateandapplypropertydescriptor).
func (current *definition) describes(written writtenNames, description *describedValue) {
	object := description.value.object

	switch {
	case !description.value.showsMembers():
		current.obligateNames(written, current.described(description))
	case object.writes(getMethod):
		current.obligateNames(written, &describedValue{
			current: current.prover.analyzer.resultOfMember(description.current, getMethod), value: unknownValue(),
		})
	case object.writes(doneValueMember):
		current.obligateNames(written, current.memberOf(description, doneValueMember))
	default:
		current.describesNoValue(written, object)
	}
}

// describesNoValue is a description without a value and without a getter. A field that the object
// itself has keeps its value. One that it does not have, or that gets a setter, is undefined, and
// so is one with a getter that becomes writable.
func (current *definition) describesNoValue(written writtenNames, description *objectValue) {
	where := current.where(written.text)
	current.obligateHidden(written, where)

	for _, asked := range current.everyField(written.names) {
		isData := asked.isData || !description.writes(writableMember) || current.holdsData(asked.name)

		if !isData || !current.owns(asked) || description.writes(setMethod) {
			current.stores(asked, current.prover.absentStored(), where)
		}
	}

	current.obligateOthers(written.names, where, func(asked *definedField) bool {
		return asked.isStated || asked.isOwn && asked.isData && !description.writes(setMethod)
	})
}

// holdsData reports whether the literal has a member that is no accessor, whose value is not known.
func (current *definition) holdsData(name string) bool {
	object := current.object.object
	if !object.writes(name) || !current.isFresh() {
		return false
	}

	held := literalField(object, name)

	return held.isKnown()
}

// absentStored is undefined as a value that a call writes.
func (prover *prover) absentStored() *describedValue {
	return &describedValue{current: prover.analyzer.checker.GetUndefinedType(), value: absentValue()}
}

// described is the value of a description that only its type shows. A description with a value and
// a getter throws, so a type that asks for one of them shows that the other one is not there
// (https://tc39.es/ecma262/multipage/ecmascript-data-types-and-values.html#sec-topropertydescriptor).
func (current *definition) described(description *describedValue) *describedValue {
	analyzer := current.prover.analyzer
	asksFor := func(name string) bool {
		member := analyzer.checker.GetPropertyOfType(description.current, name)

		return member != nil && member.Flags()&shimast.SymbolFlagsOptional == noFlags
	}

	switch {
	case description.current == nil:
		return notKnown()
	case asksFor(doneValueMember):
		return current.memberOf(description, doneValueMember)
	case asksFor(getMethod):
		return &describedValue{current: analyzer.resultOfMember(description.current, getMethod), value: unknownValue()}
	default:
		return notKnown()
	}
}

// definesAll writes each member that an object of descriptions names.
func (current *definition) definesAll(descriptions *describedValue) {
	if !descriptions.value.showsMembers() {
		current.obligateNames(current.anyName(), current.described(&describedValue{
			current: current.prover.analyzer.onlyIndexed(descriptions.current), value: unknownValue(),
		}))

		return
	}

	for _, described := range descriptions.value.object.literal {
		current.describes(writtenNames{
			names: nameSet{described.name: true},
			text:  current.memberText(described.name),
		}, current.memberOf(descriptions, described.name))
	}
}

// onlyIndexed is the type of the values of an object that has nothing but an index signature, or
// nil.
func (analyzer *Analyzer) onlyIndexed(current *shimchecker.Type) *shimchecker.Type {
	if current == nil {
		return nil
	}

	indexed := analyzer.indexedTypes(current)
	if len(indexed) != singleArgument ||
		len(shimchecker.Checker_getPropertiesOfType(analyzer.checker, current)) != settings.EmptyLength {
		return nil
	}

	return indexed[settings.FirstElement]
}

// showsMembers reports whether a value is a literal that shows the names of all its members.
func (current *value) showsMembers() bool {
	return current.object != nil && current.object.isLiteral && !current.object.hides
}

// writes reports whether an object is a literal that has a member itself.
func (object *objectValue) writes(name string) bool {
	return object != nil && object.isLiteral &&
		slices.ContainsFunc(object.literal, func(held objectField) bool { return held.name == name })
}

// memberOf is a member of a value that the prover knows as an object.
func (current *definition) memberOf(held *describedValue, name string) *describedValue {
	found := notKnown()

	if held.current != nil {
		if member := current.prover.analyzer.checker.GetPropertyOfType(held.current, name); member != nil {
			found.current = current.prover.analyzer.checker.GetTypeOfSymbol(member)
		}
	}

	if held.value.object != nil {
		found.value = current.prover.readField(held.value.object, name, nil)
	}

	return found
}

// resultOfMember is the type that a method of an object gives, or nil.
func (analyzer *Analyzer) resultOfMember(owner *shimchecker.Type, name string) *shimchecker.Type {
	member := analyzer.checker.GetPropertyOfType(owner, name)
	if member == nil {
		return nil
	}

	signatures := analyzer.callSignatures(analyzer.checker.GetTypeOfSymbol(member))
	if len(signatures) != singleArgument {
		return nil
	}

	return shimchecker.Checker_getReturnTypeOfSignature(analyzer.checker, signatures[settings.FirstElement])
}

// inherits gives the object the members of another prototype where it has none itself. What an
// object inherits stands in no type for certain, so only an object that the project shows is known
// to lose nothing by it.
func (current *definition) inherits(parent *describedValue) {
	second := current.node.Arguments()[settings.SecondArgument]
	owner, analyzer := prototypeOwner(second), current.prover.analyzer

	switch {
	case current.keepsPrototype(owner):
	case !current.isExact(prototypeOwner(current.target), &current.object),
		skipOuter(second).Kind != shimast.KindNullKeyword && !analyzer.isLibraryPrototype(second) &&
			!current.isExact(owner, &parent.value):
		current.leavesOpen(anythingShape(), current.where(current.memberText("")), current.memberText(""))
	default:
		inherited := current.inheritedFrom(parent, second)
		current.losesMembers(inherited)
		current.getsMembers(inherited)
	}
}

// inheritedFrom are the values that an object finds in a prototype.
func (current *definition) inheritedFrom(parent *describedValue, prototype *shimast.Node) map[string]*describedValue {
	inherited := map[string]*describedValue{}
	isOfClass, analyzer := prototypeOwner(prototype) != skipOuter(prototype), current.prover.analyzer

	shown := parent.current
	if literal := analyzer.standsFor(prototype); literal.Kind == shimast.KindObjectLiteralExpression {
		shown = analyzer.checker.GetTypeAtLocation(literal)
	}

	for _, given := range analyzer.fieldsGiven(prototype, shown) {
		// A field stands in each object of a class, and not on the prototype.
		if !isOfClass || !given.isOwn {
			inherited[given.name] = current.memberOf(parent, given.name)
		}
	}

	return inherited
}

// fieldsGiven are the members of a prototype by its type, of which null has none.
func (analyzer *Analyzer) fieldsGiven(prototype *shimast.Node, current *shimchecker.Type) []*definedField {
	if skipOuter(prototype).Kind == shimast.KindNullKeyword {
		return nil
	}

	return analyzer.fieldsNamedIn(current, nil)
}

// keepsPrototype reports whether the call gives a new object the prototype that it has: new.target
// is the function that new got (https://tc39.es/ecma262/multipage/ordinary-and-exotic-objects-behaviours.html,
// clause sec-ordinarycreatefromconstructor). A base class that returns another object changes this.
func (current *definition) keepsPrototype(owner *shimast.Node) bool {
	if current.target.Kind != shimast.KindThisKeyword || owner.Kind != shimast.KindMetaProperty ||
		!isMadeObject(owner) {
		return false
	}

	base := extendedBy(classAround(owner))

	return base == nil || !current.prover.analyzer.givesAnother(base)
}

// prototypeOwner is the class in an expression such as Low.prototype, or else the expression.
func prototypeOwner(expression *shimast.Node) *shimast.Node {
	expression = skipOuter(expression)
	if expression.Kind == shimast.KindPropertyAccessExpression && expression.Name().Text() == prototypeMember {
		return skipOuter(expression.Expression())
	}

	return expression
}

// isExact reports whether an object is a literal or a class of the project, so that it has no
// member that is not known.
func (current *definition) isExact(expression *shimast.Node, held *value) bool {
	analyzer := current.prover.analyzer
	if held.object != nil && held.object.isLiteral && !held.object.hides || analyzer.projectClass(expression) != nil {
		return true
	}

	literal := analyzer.standsFor(expression)

	return literal.Kind == shimast.KindObjectLiteralExpression &&
		all(literal.Properties(), func(property *shimast.Node) bool {
			_, isNameOrText := analyzer.fieldName(property)

			return isNameOrText
		})
}

// shows reports whether the object is a literal with a member.
func (current *definition) shows(name string) bool {
	literal := current.prover.analyzer.standsFor(current.target)

	return current.object.object.writes(name) || literal.Kind == shimast.KindObjectLiteralExpression &&
		slices.ContainsFunc(literal.Properties(), func(property *shimast.Node) bool {
			written, isNameOrText := current.prover.analyzer.fieldName(property)

			return isNameOrText && written == name
		})
}

// losesMembers stores what the object finds in its new prototype for each field that it does not
// have itself. A key that it does not have can be undefined before, too.
func (current *definition) losesMembers(inherited map[string]*describedValue) {
	analyzer, fields := current.prover.analyzer, current.everyField(nil)
	if class := analyzer.projectClass(current.target); class != nil {
		// A name of a weaker type, as const shop: object = Low, shows less than the class has.
		fields = append(fields, analyzer.fieldsOfType(analyzer.checker.GetTypeOfSymbol(class.Symbol()), nil)...)
	}

	for _, asked := range fields {
		stored := inherited[asked.name]
		if stored == nil {
			stored = current.prover.absentStored()
		}

		if asked.name != "" && !current.owns(asked) {
			current.stores(asked, stored, current.where(current.memberText(asked.name)))
		}
	}
}

// getsMembers writes the members of the new prototype that the object does not have itself.
func (current *definition) getsMembers(inherited map[string]*describedValue) {
	isOwn := func(asked *definedField) bool { return asked.name != "" && current.owns(asked) }

	for _, name := range slices.Sorted(maps.Keys(inherited)) {
		names := nameSet{name: true}
		if !current.shows(name) && !slices.ContainsFunc(current.everyField(names), isOwn) {
			current.obligateNames(writtenNames{names: names, text: current.memberText(name)}, inherited[name])
		}
	}
}

// owns reports whether the object has a field itself: a literal that shows it, an object of a class
// with the field, or the class with a static member. A deleted field that has to be there has its
// own message.
func (current *definition) owns(asked *definedField) bool {
	owner := prototypeOwner(current.target)
	if asked.class != nil && asked.isStatic == (owner == skipOuter(current.target)) &&
		asked.class == current.prover.analyzer.projectClass(owner) {
		return true
	}

	return asked.isOwn || current.shows(asked.name) && (!asked.optional || current.isFresh())
}

// isFresh reports whether no other code can have changed the object since it was made.
func (current *definition) isFresh() bool {
	object, epoch := current.object.object, current.prover.epoch

	return object != nil && !object.identity.stale(epoch) && (!object.mutable || epoch <= object.epoch)
}

// isLibraryPrototype reports whether an expression is the prototype of a class of the library,
// which has only what the library declares.
func (analyzer *Analyzer) isLibraryPrototype(expression *shimast.Node) bool {
	owner := prototypeOwner(expression)
	if owner == skipOuter(expression) {
		return false
	}

	symbol := analyzer.checker.GetSymbolAtLocation(owner)

	return symbol != nil && symbol.ValueDeclaration() != nil &&
		isStandardLibraryFile(sourceFileOf(symbol.ValueDeclaration()))
}

// removes deletes a member: one that the type states without a question mark is gone.
func (current *definition) removes(written writtenNames) {
	where := current.where(written.text)
	current.obligateHidden(written, where)

	for _, asked := range current.everyField(written.names) {
		if !asked.optional && !asked.method {
			current.leavesOpen(asked.shape, where, written.text+" (deleted)")
		}
	}

	current.obligateOthers(written.names, where, func(asked *definedField) bool { return asked.optional })
}

// obligateNames records the obligations of a value that is written under one of some names.
func (current *definition) obligateNames(written writtenNames, stored *describedValue) {
	where := current.where(written.text)
	current.obligateHidden(written, where)

	if array := current.object.array; array != nil && (written.names == nil || written.names[lengthProperty]) {
		current.prover.assignLength(array, where)
	}

	for _, asked := range current.everyField(written.names) {
		current.stores(asked, stored, where)
	}

	current.obligateOthers(written.names, where, func(asked *definedField) bool {
		return current.prover.analyzer.fitsField(stored.current, asked)
	})
}

// obligateOthers leaves a write open when the project has another type for the same object, and the
// call does not keep a field of it: TypeScript takes { size: number } as { size?: number | string }, too.
func (current *definition) obligateOthers(names nameSet, where place, keeps func(asked *definedField) bool) {
	analyzer := current.prover.analyzer
	if current.isOpen || isLiteralOfParts(skipOuter(current.target)) {
		return
	}

	shown := analyzer.typesAt(current.target)
	first := analyzer.firstTypes(current.target, names)
	isChanged := func(asked *definedField) bool { return !keeps(asked) }

	for _, other := range analyzer.typesOfObjects() {
		if !slices.Contains(shown, other) && slices.ContainsFunc(analyzer.fieldsOfType(other, names), isChanged) &&
			slices.ContainsFunc(first, func(made *shimchecker.Type) bool {
				return analyzer.checker.IsTypeAssignableTo(made, other)
			}) {
			current.leavesOpen(anythingShape(), where, where.target.what(where.path)+
				" (another type of the project stands for the same object)")

			return
		}
	}
}

func isLiteralOfParts(node *shimast.Node) bool {
	return node.Kind == shimast.KindObjectLiteralExpression || node.Kind == shimast.KindArrayLiteralExpression
}

// firstTypes are the types with which the object of an expression can be made. TypeScript gives an
// object only names whose type takes the one it has, so each other type of it takes one of these.
// One with a member of the type any fits everywhere and says nothing.
func (analyzer *Analyzer) firstTypes(expression *shimast.Node, names nameSet) []*shimchecker.Type {
	if made := analyzer.madeAs(expression); made != nil {
		return analyzer.unionParts(made)
	}

	shown := analyzer.typesAt(expression)

	return slices.DeleteFunc(slices.Clone(analyzer.typesOfObjects()), func(made *shimchecker.Type) bool {
		return !slices.ContainsFunc(shown, func(part *shimchecker.Type) bool {
			return analyzer.checker.IsTypeAssignableTo(made, part)
		}) || slices.ContainsFunc(analyzer.fieldsOfType(made, names), func(asked *definedField) bool {
			return asked.current.Flags()&(shimchecker.TypeFlagsAny|shimchecker.TypeFlagsNever) != noFlags
		})
	})
}

// madeAs is the type with which the literal is made that an expression always stands for, or nil.
func (analyzer *Analyzer) madeAs(expression *shimast.Node) *shimchecker.Type {
	literal := analyzer.standsFor(expression)
	if !isLiteralOfParts(literal) {
		return nil
	}

	if given := analyzer.checker.GetContextualType(literal, noFlags); given != nil &&
		given.Flags()&(shimchecker.TypeFlagsAnyOrUnknown|shimchecker.TypeFlagsInstantiable) == noFlags {
		return given
	}

	return analyzer.checker.GetTypeAtLocation(literal)
}

// typesOfObjects are the types of the objects that the project writes, names or gets.
func (analyzer *Analyzer) typesOfObjects() []*shimchecker.Type {
	if analyzer.objectsTyped != nil {
		return analyzer.objectsTyped
	}

	seen := map[*shimchecker.Type]bool{}
	analyzer.objectsTyped = []*shimchecker.Type{}

	for _, file := range slices.DeleteFunc(slices.Clone(analyzer.program.SourceFiles()), analyzer.isOutside) {
		visitAll(file.AsNode(), func(node *shimast.Node) { analyzer.addTypesStated(node, seen) })
	}

	return analyzer.objectsTyped
}

// addTypesStated adds the types of a node that were not seen before.
func (analyzer *Analyzer) addTypesStated(node *shimast.Node, seen map[*shimchecker.Type]bool) {
	for _, made := range analyzer.typesStated(node) {
		if !seen[made] && made.Flags()&shimchecker.TypeFlagsObject != noFlags {
			seen[made], analyzer.objectsTyped = true, append(analyzer.objectsTyped, made)
		}
	}
}

// typesStated are the types that a node writes, or that something with a name gets. A literal in a
// place with a type is reached only through that type.
func (analyzer *Analyzer) typesStated(node *shimast.Node) []*shimchecker.Type {
	switch node.Kind {
	case shimast.KindObjectLiteralExpression, shimast.KindArrayLiteralExpression:
		if analyzer.checker.GetContextualType(node, noFlags) != nil {
			return nil
		}

		return []*shimchecker.Type{analyzer.checker.GetTypeAtLocation(node)}
	case shimast.KindArrayType, shimast.KindTupleType, shimast.KindMappedType, shimast.KindVariableDeclaration,
		shimast.KindParameter, shimast.KindPropertyDeclaration, shimast.KindPropertySignature,
		shimast.KindBindingElement:
		return analyzer.unionParts(analyzer.checker.GetTypeAtLocation(node))
	default:
		return analyzer.typesMade(node)
	}
}

// stores records the obligations of a value for one field. A function writes a value of any
// type, so its type is compared, too, and a function in it is not proven to give a condition.
func (current *definition) stores(asked *definedField, stored *describedValue, where place) {
	prover := current.prover

	switch {
	case asked.current != nil && !prover.analyzer.fitsField(stored.current, asked):
		current.leavesOpen(asked.shape, where, where.target.what(where.path)+
			" (a value whose type is not known to fit)")
	case prover.analyzer.hasConditions(asked.shape):
		prover.storeUnder(asked.shape, current.object, stored.value, where.at("", nil, asked.optional))
	default:
	}
}

// fitsField reports whether the type of a value shows that it can stand in a field.
func (analyzer *Analyzer) fitsField(given *shimchecker.Type, asked *definedField) bool {
	if given == nil || given.Flags()&shimchecker.TypeFlagsAnyOrUnknown != noFlags {
		return asked.current.Flags()&shimchecker.TypeFlagsAnyOrUnknown != noFlags
	}

	return analyzer.checker.IsTypeAssignableTo(given, asked.current) && !asked.givesCondition
}

// where is the place of a value that the call writes.
func (current *definition) where(text string) place {
	return place{
		node:      current.node,
		target:    target("value assigned to "+text, "", storesText+text, equalsText),
		path:      "",
		condition: nil,
		optional:  false,
		written:   false,
	}
}

// definedField is a field that a call can write.
type definedField struct {
	*field

	// current is its type, or nil for a field that only its shape shows.
	current *shimchecker.Type
	// class is the one that writes the member, and isStatic says that the class itself has it.
	class    *shimast.Node
	isStatic bool
	// givesCondition marks a function whose parameters or result have a condition.
	givesCondition bool
	// isOwn marks a field that each object of a class has itself, and isData one that is no
	// accessor.
	isOwn, isData bool
	// isStated marks a field of an interface, which does not say how the object has it.
	isStated bool
}

// everyField are the fields and elements that a name can stand for, by the type of the
// expression and by the one that the object itself has.
func (current *definition) everyField(names nameSet) []*definedField {
	analyzer := current.prover.analyzer
	written := analyzer.writtenType(current.target)

	shapes := valuesUnder(written, names)
	if element := analyzer.elementType(written); element != nil {
		shapes = append(shapes, element)
	}

	if own := current.object.array; own != nil && own.element != nil {
		shapes = append(shapes, own.element)
	}

	fields := unnamedFields(shapes)
	if current.object.object != nil {
		fields = append(fields, analyzer.fieldsOfChoices(current.object.object, names)...)
	}

	found := analyzer.fieldsTyped(current.target, names)
	for _, asked := range fields {
		found = append(
			found,
			&definedField{
				field:          asked,
				current:        nil,
				class:          nil,
				givesCondition: false,
				isOwn:          false,
				isData:         false,
				isStated:       false,
				isStatic:       false,
			},
		)
	}

	return found
}

// fieldsOfChoices are the fields with a condition that an object got with its own type, which an
// expression with a weaker one does not show.
func (analyzer *Analyzer) fieldsOfChoices(object *objectValue, names nameSet) []*field {
	var found []*field

	for _, choice := range object.choices() {
		if choice.shape != nil {
			found = append(found, analyzer.fieldsAsked(choice.shape, names)...)
			found = append(found, unnamedFields(valuesUnder(choice.shape, names))...)
		}
	}

	return found
}

// unnamedFields are the places for the values under the keys of an object or a list.
func unnamedFields(shapes []*shape) []*field {
	found := make([]*field, settings.EmptyLength, len(shapes))
	for _, under := range shapes {
		found = append(found, &field{
			shape: under, name: "", optional: false, readonly: false, private: false, numeric: false, method: false,
			computed: false, inferred: false,
		})
	}

	return found
}

// fieldsTyped are the members of the type of an expression that a name can stand for. What
// stands in the place of a member of the library is no value of the project.
func (analyzer *Analyzer) fieldsTyped(object *shimast.Node, names nameSet) []*definedField {
	parts := analyzer.typesAt(object)

	found := make([]*definedField, settings.EmptyLength, len(parts))
	for _, part := range parts {
		found = append(found, analyzer.fieldsOfType(part, names)...)
	}

	return found
}

func (analyzer *Analyzer) fieldsOfType(current *shimchecker.Type, names nameSet) []*definedField {
	found := analyzer.fieldsNamedIn(current, names)
	if names != nil && all(slices.Collect(maps.Keys(names)), func(name string) bool {
		return strings.HasPrefix(name, symbolNamePrefix) || analyzer.checker.GetPropertyOfType(current, name) != nil
	}) {
		// An index signature is one for texts and numbers.
		return found
	}

	return append(found, analyzer.fieldsIndexed(current, names)...)
}

func (analyzer *Analyzer) fieldsNamedIn(current *shimchecker.Type, names nameSet) []*definedField {
	var found []*definedField

	for _, property := range shimchecker.Checker_getPropertiesOfType(analyzer.checker, current) {
		if (names == nil || names[property.Name()]) && !isLibraryMember(property) {
			found = append(found, analyzer.fieldTyped(property))
		}
	}

	return found
}

// namesEach reports whether a type has a member for each of some names.
func (analyzer *Analyzer) namesEach(current *shimchecker.Type, names nameSet) bool {
	return names != nil && all(slices.Collect(maps.Keys(names)), func(name string) bool {
		return analyzer.checker.GetPropertyOfType(current, name) != nil
	})
}

// fieldsIndexed are the values behind the index signatures of a type under which one of some names,
// or any name, can stand. A signature for numbers says nothing about a name that is no number
// (https://www.typescriptlang.org/docs/handbook/2/objects.html#index-signatures).
func (analyzer *Analyzer) fieldsIndexed(current *shimchecker.Type, names nameSet) []*definedField {
	var found []*definedField

	for _, signature := range shimchecker.Checker_getIndexInfosOfType(analyzer.checker, current) {
		if names != nil && signature.KeyType().Flags()&shimchecker.TypeFlagsNumber != noFlags &&
			!names.hasOne(isNumberName) {
			continue
		}

		under := signature.ValueType()
		found = append(found, &definedField{
			field: &field{
				shape: anythingShape(), name: "", optional: true, readonly: false, private: false, numeric: false,
				method: false, computed: false, inferred: false,
			},
			current:        under,
			class:          nil,
			givesCondition: analyzer.givesCondition(under),
			isOwn:          false,
			isData:         false,
			isStated:       false,
			isStatic:       false,
		})
	}

	return found
}

// annotatedShape is the declared type of a member, or a shape without checks.
func (analyzer *Analyzer) annotatedShape(property *shimast.Symbol) *shape {
	return cmp.Or(analyzer.annotatedType(property), anythingShape())
}

func (analyzer *Analyzer) fieldTyped(property *shimast.Symbol) *definedField {
	current := analyzer.checker.GetTypeOfSymbol(property)
	isOptional := property.Flags()&shimast.SymbolFlagsOptional != noFlags
	isMethod := property.Flags()&shimast.SymbolFlagsMethod != noFlags

	found := &definedField{
		field: &field{
			shape: analyzer.annotatedShape(property), name: property.Name(), optional: isOptional, readonly: false,
			private: false, numeric: false, method: isMethod, computed: false, inferred: false,
		},
		current:        current,
		givesCondition: analyzer.givesCondition(current),
		class:          nil,
		// Each class has its own prototype, which no declaration shows.
		isOwn:    property.Flags()&shimast.SymbolFlagsPrototype != noFlags,
		isData:   isMethod,
		isStated: false,
		isStatic: false,
	}

	for _, declaration := range property.Declarations() {
		isField := slices.Contains([]shimast.Kind{
			shimast.KindPropertyDeclaration, shimast.KindParameter, shimast.KindPropertyAssignment,
			shimast.KindShorthandPropertyAssignment,
		}, declaration.Kind)
		found.isData = found.isData || isField
		found.isStated = found.isStated || slices.Contains([]shimast.Kind{
			shimast.KindPropertySignature, shimast.KindMethodSignature,
		}, declaration.Kind)

		if isClass(declaration.Parent) {
			found.class, found.isStatic = declaration.Parent, isStaticMember(declaration)
		}

		found.isOwn = found.isOwn || isField && !isOptional && !isStaticMember(declaration)
	}

	return found
}

// givesCondition reports whether a type is a function that gets or gives a value with a
// condition.
func (analyzer *Analyzer) givesCondition(current *shimchecker.Type) bool {
	return slices.ContainsFunc(analyzer.callSignatures(current), func(signature *shimchecker.Signature) bool {
		return analyzer.callHoldsCondition(signature, newConditionSearch())
	})
}

// typesAt are the types of an expression: the members of a union, or the class of this.
func (analyzer *Analyzer) typesAt(expression *shimast.Node) []*shimchecker.Type {
	return analyzer.unionParts(analyzer.checker.GetTypeAtLocation(expression))
}

// obligateHidden leaves a write open whose field neither the type of the object nor the object
// itself shows, as for a parameter of the type object or a name that the type does not have.
func (current *definition) obligateHidden(written writtenNames, where place) {
	analyzer := current.prover.analyzer
	if current.object.showsMembers() || current.object.array != nil {
		return
	}

	shows := func(part *shimchecker.Type) bool {
		return len(analyzer.indexedTypes(part)) > settings.EmptyLength ||
			analyzer.namesEach(part, written.names)
	}

	if !all(analyzer.typesAt(current.target), shows) {
		current.leavesOpen(anythingShape(), where, written.text)
	}
}

func (current *definition) leavesOpen(declared *shape, where place, description string) {
	current.isOpen = true
	current.prover.obligateUnknown(declared, where, description)
}
