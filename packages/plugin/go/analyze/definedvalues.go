package analyze

import (
	"maps"
	"slices"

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
}

// writtenNames are the names that a call can write. text shows them in a message.
type writtenNames struct {
	names nameSet
	text  string
}

// storedValue is a value that the call writes, with its type, or nil when that is not known.
type storedValue struct {
	current *shimchecker.Type
	value   value
}

func notKnown() *storedValue { return &storedValue{current: nil, value: unknownValue()} }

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
			object: arguments[slices.Index(node.Arguments(), target)],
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
func (current *definition) argument(arguments []value, position int) *storedValue {
	if position >= len(arguments) {
		return notKnown()
	}

	return &storedValue{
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
func (current *definition) writesNamed(function standardFunction, given *storedValue) {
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
func (current *definition) describes(written writtenNames, description *storedValue) {
	object := description.value.object

	switch {
	case !description.value.showsMembers():
		current.obligateNames(written, current.described(description))
	case object.writes(getMethod):
		current.obligateNames(written, &storedValue{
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
		isWritten := current.holds(asked.name)
		isData := asked.isData || isWritten && current.holdsData(asked.name) || !description.writes(writableMember)

		if !isData || !asked.isOwn && !isWritten || description.writes(setMethod) {
			current.stores(asked, current.prover.absentStored(), where)
		}
	}
}

// holds reports whether the object is a literal that has a member itself, and that no other code
// can have changed since.
func (current *definition) holds(name string) bool {
	object := current.object.object

	return object.writes(name) && !object.identity.stale(current.prover.epoch) &&
		(!object.mutable || current.prover.epoch <= object.epoch)
}

// holdsData reports whether a member of the literal is no accessor, whose value is not known.
func (current *definition) holdsData(name string) bool {
	held := literalField(current.object.object, name)

	return held.isKnown()
}

// absentStored is undefined as a value that a call writes.
func (prover *prover) absentStored() *storedValue {
	return &storedValue{current: prover.analyzer.checker.GetUndefinedType(), value: absentValue()}
}

// described is the value of a description that only its type shows. A description with a value and
// a getter throws, so a type that asks for one of them shows that the other one is not there
// (https://tc39.es/ecma262/multipage/ecmascript-data-types-and-values.html#sec-topropertydescriptor).
func (current *definition) described(description *storedValue) *storedValue {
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
		return &storedValue{current: analyzer.resultOfMember(description.current, getMethod), value: unknownValue()}
	default:
		return notKnown()
	}
}

// definesAll writes each member that an object of descriptions names.
func (current *definition) definesAll(descriptions *storedValue) {
	if !descriptions.value.showsMembers() {
		current.obligateNames(current.anyName(), current.described(&storedValue{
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
func (current *definition) memberOf(held *storedValue, name string) *storedValue {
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

// inherits gives the object the members of another prototype where it has none itself. One with
// the type of the object keeps every condition. Without elements in the new prototype a key that
// the object does not have is undefined, as before.
func (current *definition) inherits(parent *storedValue) {
	prover, second := current.prover, current.node.Arguments()[settings.SecondArgument]
	if slices.Equal(prover.analyzer.typesAt(current.target), prover.analyzer.typesAt(second)) {
		return
	}

	isEmpty := skipOuter(second).Kind == shimast.KindNullKeyword
	hasElements := !isEmpty && !prover.analyzer.isLibraryPrototype(second)

	missing := slices.DeleteFunc(current.everyField(nil), func(asked *definedField) bool {
		return asked.isOwn || asked.name == "" && !hasElements || current.holds(asked.name)
	})

	for _, asked := range missing {
		stored := current.inherited(parent, asked)
		if isEmpty {
			stored = prover.absentStored()
		}

		current.stores(asked, stored, current.where(current.memberText(asked.name)))
	}
}

// inherited is what an object finds for a field in its new prototype.
func (current *definition) inherited(parent *storedValue, asked *definedField) *storedValue {
	if asked.name == "" {
		return &storedValue{current: current.prover.analyzer.onlyIndexed(parent.current), value: unknownValue()}
	}

	return current.memberOf(parent, asked.name)
}

// isLibraryPrototype reports whether an expression is the prototype of a class of the library,
// which has only what the library declares.
func (analyzer *Analyzer) isLibraryPrototype(expression *shimast.Node) bool {
	member := skipOuter(expression)
	if member.Kind != shimast.KindPropertyAccessExpression || member.Name().Text() != prototypeMember {
		return false
	}

	symbol := analyzer.checker.GetSymbolAtLocation(member.Name())

	return symbol != nil && len(symbol.Declarations()) > settings.EmptyLength && isLibraryMember(symbol)
}

// removes deletes a member: one that the type states without a question mark is gone.
func (current *definition) removes(written writtenNames) {
	where := current.where(written.text)
	current.obligateHidden(written, where)

	for _, asked := range current.everyField(written.names) {
		if !asked.optional && !asked.method {
			current.prover.obligateUnknown(asked.shape, where, written.text+" (deleted)")
		}
	}
}

// obligateNames records the obligations of a value that is written under one of some names.
func (current *definition) obligateNames(written writtenNames, stored *storedValue) {
	where := current.where(written.text)
	current.obligateHidden(written, where)

	if array := current.object.array; array != nil && (written.names == nil || written.names[lengthProperty]) {
		current.prover.assignLength(array, where)
	}

	for _, asked := range current.everyField(written.names) {
		current.stores(asked, stored, where)
	}
}

// stores records the obligations of a value for one field. A function writes a value of any
// type, so its type is compared, too, and a function in it is not proven to give a condition.
func (current *definition) stores(asked *definedField, stored *storedValue, where place) {
	prover := current.prover

	switch {
	case asked.current != nil && !prover.analyzer.fitsField(stored.current, asked):
		prover.obligateUnknown(asked.shape, where, where.target.what(where.path)+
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
	// givesCondition marks a function whose parameters or result have a condition.
	givesCondition bool
	// isOwn marks a field that each object of a class, or a class, has itself, and isData one
	// that is no getter there.
	isOwn, isData bool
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
			&definedField{field: asked, current: nil, givesCondition: false, isOwn: false, isData: false},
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
		found = append(found, &field{shape: under, name: "", optional: false, readonly: false, method: false})
	}

	return found
}

// fieldsTyped are the members of the type of an expression that a name can stand for. What
// stands in the place of a member of the library is no value of the project.
func (analyzer *Analyzer) fieldsTyped(object *shimast.Node, names nameSet) []*definedField {
	var found []*definedField

	for _, part := range analyzer.typesAt(object) {
		found = append(found, analyzer.fieldsNamedIn(part, names)...)
		if !analyzer.namesEach(part, names) {
			found = append(found, analyzer.fieldsIndexed(part)...)
		}
	}

	return found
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

// fieldsIndexed are the values behind the index signatures of a type.
func (analyzer *Analyzer) fieldsIndexed(current *shimchecker.Type) []*definedField {
	indexed := analyzer.indexedTypes(current)

	found := make([]*definedField, settings.EmptyLength, len(indexed))
	for _, under := range indexed {
		found = append(found, &definedField{
			field:   &field{shape: anythingShape(), name: "", optional: true, readonly: false, method: false},
			current: under, givesCondition: analyzer.givesCondition(under), isOwn: false, isData: false,
		})
	}

	return found
}

func (analyzer *Analyzer) fieldTyped(property *shimast.Symbol) *definedField {
	current := analyzer.checker.GetTypeOfSymbol(property)
	isField := slices.ContainsFunc(property.Declarations(), func(declaration *shimast.Node) bool {
		return declaration.Kind == shimast.KindPropertyDeclaration || declaration.Kind == shimast.KindParameter
	})
	isOptional := property.Flags()&shimast.SymbolFlagsOptional != noFlags

	return &definedField{
		field: &field{
			shape: analyzer.fieldShape(property), name: property.Name(), optional: isOptional, readonly: false,
			method: property.Flags()&shimast.SymbolFlagsMethod != noFlags,
		},
		current:        current,
		givesCondition: analyzer.givesCondition(current),
		isOwn: !isOptional &&
			(isField || slices.ContainsFunc(property.Declarations(), isStaticMember)),
		isData: isField,
	}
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
		current.prover.obligateUnknown(anythingShape(), where, written.text)
	}
}
