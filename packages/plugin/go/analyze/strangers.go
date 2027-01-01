package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// A call of a function value runs a function that the analysis cannot name. It
// borrows its arguments, as every parameter does, unless a function that can
// stand there does more. TypeScript accepts a function with a weaker parameter
// type in the place of another one, and the type of the value does not show it:
// so every function counts that the project writes, declares or gets from outside.
// Which of them reaches the call is not asked, because an assertion, any and a
// method parameter hide it.

// lentParameter is a parameter that a function nobody can name can have.
type lentParameter struct {
	// entry is the type of the parameter, which an argument has to fit, or nil when
	// it does not show that.
	entry *shape
	// declared is the type through which the function reaches the argument, or nil
	// when it is not known.
	declared *shape
	// written is set when the function can write the argument.
	written bool
	// waits is set when the function relies after an await on a readonly field of the
	// argument.
	waits bool
}

// strangeWrite is a question about a value of a type: what a function nobody can name can
// do with it.
type strangeWrite struct {
	value    *shape
	question strangeQuestion
}

type strangeQuestion int

const (
	// canWrite asks whether one can write the value at all.
	canWrite strangeQuestion = iota
	// canBreak asks whether one can break a condition of it, now or later.
	canBreak
	// canWait asks whether one relies after an await on what the value was before.
	canWait
)

// refusedOwner is a question about a class and the type of a receiver.
type refusedOwner struct {
	owner    *shimast.Node
	receiver *shimchecker.Type
}

// strangers are the parameters of every function that can be a function value,
// each with a body only when that body itself writes or keeps the argument: what the
// function gives to another one that nobody can name is asked of that one.
func (analyzer *Analyzer) strangers() map[lentParameter]bool {
	if analyzer.strangeParameters == nil {
		analyzer.strangeParameters = map[lentParameter]bool{}
		add := func(parameter lentParameter) { analyzer.strangeParameters[parameter] = true }

		for _, file := range slices.DeleteFunc(slices.Clone(analyzer.program.SourceFiles()), analyzer.isOutside) {
			visitAll(file.AsNode(), func(node *shimast.Node) { analyzer.addStrangers(node, add) })
		}

		analyzer.addBrought(add)
	}

	return analyzer.strangeParameters
}

// addStrangers adds the parameters of a function or of a type of functions, and
// what a function of the library that is read as a value can write.
func (analyzer *Analyzer) addStrangers(node *shimast.Node, add func(parameter lentParameter)) {
	switch {
	case analyzer.readsLibraryStore(node):
		for _, stored := range analyzer.storedThere(node) {
			add(lentParameter{entry: stored, declared: stored, written: true, waits: false})
		}
	case node.Kind == shimast.KindNewExpression:
		analyzer.addSettledStranger(node, add)
	case !shimast.IsFunctionLike(node):
	case node.Body() == nil:
		analyzer.addDeclaredStranger(node, add)
	default:
		analyzer.addSeenStranger(node, add)
	}
}

// addSettledStranger adds the function that settles a new Promise: whoever waits for the
// promise gets what it is called with, under the type of the promise.
func (analyzer *Analyzer) addSettledStranger(creation *shimast.Node, add func(parameter lentParameter)) {
	made := analyzer.checker.GetTypeAtLocation(creation)
	if made == nil || made.Symbol() == nil || made.Symbol().Name() != promiseTypeName ||
		!slices.ContainsFunc(analyzer.typeArguments(made), analyzer.isReferenceType) {
		return
	}

	if written := creation.TypeArguments(); len(written) > settings.EmptyLength {
		settled := analyzer.shapeOf(written[settings.FirstElement])
		add(lentParameter{entry: settled, declared: settled, written: true, waits: false})

		return
	}

	// TypeScript infers the type of the promise, so only what goes in is shown.
	add(lentParameter{entry: analyzer.settledWith(creation), declared: nil, written: true, waits: false})
}

// settledWith is the type that the function which settles a new Promise asks for, when the
// code shows the executor and the type of that function in it, or nil.
func (analyzer *Analyzer) settledWith(creation *shimast.Node) *shape {
	if len(creation.Arguments()) == settings.EmptyLength {
		return nil
	}

	settle := firstParameter(analyzer.functionValue(creation.Arguments()[settings.FirstElement]))
	if settle == nil || settle.Type() == nil || settle.Type().Kind != shimast.KindFunctionType {
		return nil
	}

	value := firstParameter(settle.Type())
	if value == nil {
		return nil
	}

	return analyzer.argumentShape(value)
}

// firstParameter is the first parameter of a function or of a type of functions, or nil.
func firstParameter(function *shimast.Node) *shimast.Node {
	if function == nil || !shimast.IsFunctionLike(function) ||
		len(argumentParameters(function)) == settings.EmptyLength {
		return nil
	}

	return argumentParameters(function)[settings.FirstElement]
}

// addDeclaredStranger adds the parameters of a function without a visible body: it can do
// everything that their types allow.
func (analyzer *Analyzer) addDeclaredStranger(declaration *shimast.Node, add func(parameter lentParameter)) {
	for _, parameter := range argumentParameters(declaration) {
		if parameter.Type() == nil {
			continue
		}

		if declared := analyzer.argumentShape(parameter); !holdsNoObject(declared) {
			add(lentParameter{
				entry: declared, declared: declared, waits: false,
				written: !analyzer.readsThrough(parameter, declared),
			})
		}
	}
}

// addSeenStranger adds the parameters that a visible body writes or keeps.
func (analyzer *Analyzer) addSeenStranger(function *shimast.Node, add func(parameter lentParameter)) {
	effects := analyzer.effectsOf(function)

	for index, parameter := range argumentParameters(function) {
		if lent := analyzer.seenLent(parameter, effects.at(index)); lent != nil {
			add(*lent)
		}
	}

	if effects.further.outlives() && singleParameters(function) == len(argumentParameters(function)) {
		// The object arguments reaches every argument.
		add(lentParameter{entry: nil, declared: nil, written: true, waits: false})
	}
}

// seenLent is a parameter that a visible body writes or keeps, or nil for one that
// it only reads.
func (analyzer *Analyzer) seenLent(parameter *shimast.Node, effect parameterEffect) *lentParameter {
	var declared *shape
	if parameter.Type() != nil {
		declared = analyzer.argumentShape(parameter)
	}

	writes := effect.written || effect.unseen && !analyzer.readsThrough(parameter, declared)
	if !writes && !effect.outlives() {
		return nil
	}

	entry := declared
	if effect.loosened || effect.asserted {
		declared = nil
	}

	return &lentParameter{entry: entry, declared: declared, written: writes, waits: effect.reliesAfterAwait(entry)}
}

// reliesAfterAwait reports whether a body relies after an await on a readonly field of its
// argument, which it does not read again.
func (effect parameterEffect) reliesAfterAwait(declared *shape) bool {
	return effect.awaited != nil && (declared == nil || fixesFields(declared, map[*shape]bool{}))
}

// outlives reports whether a visible body still reaches an argument after the call.
func (effect parameterEffect) outlives() bool {
	return effect.kept != nil && !effect.kept.isGuessed() || effect.awaited != nil
}

// staysInCall reports whether nothing but the result of a call can reach an argument after it.
func (effect parameterEffect) staysInCall() bool {
	return effect.escaped == nil && effect.awaited == nil
}

func (analyzer *Analyzer) isOutside(file *shimast.SourceFile) bool {
	return !analyzer.isProjectFile(file)
}

// readsThrough reports whether nobody can write an argument through its parameter: by the shape
// of the parameter, or by its type, which alone shows the type arguments of a generic type.
func (analyzer *Analyzer) readsThrough(parameter *shimast.Node, declared *shape) bool {
	return analyzer.isReadonlyShape(declared) || analyzer.readonlyParameter(parameter)
}

func (analyzer *Analyzer) isReadonlyShape(declared *shape) bool {
	return declared != nil && analyzer.deeplyReadonly(declared, map[*shape]bool{})
}

// addBrought adds the parameters of the functions that the project gets from
// outside, alone or as members of an object.
func (analyzer *Analyzer) addBrought(add func(parameter lentParameter)) {
	index := analyzer.memberIndex()
	if index.bringsAll {
		add(lentParameter{entry: nil, declared: nil, written: true, waits: false})

		return
	}

	for current := range index.searched {
		analyzer.addSignatures(current, add)

		for _, member := range shimchecker.Checker_getPropertiesOfType(analyzer.checker, current) {
			analyzer.addSignatures(shimchecker.Checker_getTypeOfSymbol(analyzer.checker, member), add)
		}
	}
}

func (analyzer *Analyzer) addSignatures(current *shimchecker.Type, add func(parameter lentParameter)) {
	signatures := slices.Concat(analyzer.callSignatures(current),
		shimchecker.Checker_getSignaturesOfType(analyzer.checker, current, shimchecker.SignatureKindConstruct))
	for _, signature := range signatures {
		declaration := signature.Declaration()
		if declaration != nil && !isStandardLibraryFile(sourceFileOf(declaration)) {
			analyzer.addDeclaredStranger(declaration, add)
		}
	}
}

// canStrangerWrite reports whether a function that nobody can name can write a value
// of a type, whatever the type it is called through says; and canStrangerBreak
// whether one of them can break a condition of it, now or later.
func (analyzer *Analyzer) canStrangerWrite(value *shape) bool {
	return analyzer.asksStrangers(strangeWrite{value: value, question: canWrite})
}

func (analyzer *Analyzer) canStrangerBreak(value *shape) bool {
	return analyzer.asksStrangers(strangeWrite{value: value, question: canBreak})
}

func (analyzer *Analyzer) canStrangerWait(value *shape) bool {
	return analyzer.asksStrangers(strangeWrite{value: value, question: canWait})
}

func (analyzer *Analyzer) asksStrangers(asked strangeWrite) bool {
	if known, found := analyzer.strangeWrites[asked]; found {
		return known
	}

	reached := analyzer.reachedValue(asked.value)
	answer := false

	for parameter := range analyzer.strangers() {
		answer = answer || parameter.does(asked.question) && reached.isReachedBy(parameter.entry) &&
			(asked.question != canBreak || reached.isBrokenBy(parameter.declared))
	}

	analyzer.strangeWrites[asked] = answer

	return answer
}

// does reports whether a function does with one parameter what is asked, when it reaches a
// value through it. What it breaks depends on the value.
func (parameter lentParameter) does(question strangeQuestion) bool {
	switch question {
	case canWait:
		return parameter.waits
	case canWrite:
		return parameter.written
	case canBreak:
		return true
	default:
		return false
	}
}

// breaksShared reports whether a write through one object type breaks a condition of a
// field that both types have.
func (analyzer *Analyzer) breaksShared(target, source *shape) bool {
	return slices.ContainsFunc(source.fields, func(relied *field) bool {
		written, found := target.field(relied.name)

		return found && (!written.readonly || !holdsNoObject(written.shape)) &&
			!analyzer.preservesShown(written.shape, relied.shape)
	})
}

// canBeSame is canBeOneObject with the members that the shapes leave out.
func (analyzer *Analyzer) canBeSame(target, source *shape) bool {
	if analyzer.unseenIn(target).scalar || analyzer.unseenIn(source).scalar {
		return false
	}

	if target.kind != shapeFunction && source.kind != shapeFunction &&
		(analyzer.unseenIn(target).collects || analyzer.unseenIn(source).collects) {
		return true
	}

	return canBeOneObject(analyzer.completed(target), analyzer.completed(source))
}

// canBeOneObject reports whether an object of one type can be one of another, where a
// function is none.
func canBeOneObject(target, source *shape) bool {
	if target.kind == shapeFunction || source.kind == shapeFunction || areDistinct(target, source) {
		return false
	}

	return !isPlainObject(target) || !isPlainObject(source) ||
		(fits(source, target) || fits(target, source)) && !areUnrelated(source, target)
}

// areDistinct reports whether the kinds of two types show that no object has both. An
// object type that a list or a collection fits as well shows nothing.
func areDistinct(first, second *shape) bool {
	collections := collectionKinds()

	switch {
	case first.kind == shapeObject:
		return slices.Contains(collections, second.kind) && hasOwnField(first)
	case second.kind == shapeObject:
		return slices.Contains(collections, first.kind) && hasOwnField(second)
	default:
		return slices.Contains(collections, first.kind) && slices.Contains(collections, second.kind) &&
			placesOf(first) != placesOf(second)
	}
}

func collectionKinds() []shapeKind { return []shapeKind{shapeArray, shapeTuple, shapeMap, shapeSet} }

// placesOf is the kind of a collection, where a tuple is an array.
func placesOf(collection *shape) shapeKind {
	if collection.kind == shapeTuple {
		return shapeArray
	}

	return collection.kind
}

// hasOwnField reports whether an object type asks for a field that no list and no
// collection has.
func hasOwnField(declared *shape) bool {
	return declared.kind == shapeObject && slices.ContainsFunc(declared.fields, func(current *field) bool {
		return !current.optional && !current.method && !isNumbered(current.name) &&
			!slices.Contains([]string{lengthName, sizeName}, current.name)
	})
}

// isGuessed reports whether a place is one of a function that nobody can name.
func (place *keptPlace) isGuessed() bool { return place.node == nil || place.elsewhere }

// isLentOnly reports whether an argument stays with the caller although something can
// hold it after the call: whoever does keeps every condition of the holder.
func (walker *ownershipWalker) isLentOnly(lent *lentArgument, current *holder) bool {
	shown := current.shownType()
	if walker.summary != nil || lent.effect.loosened || shown == nil {
		return false
	}

	held := walker.heldAs(lent)

	return held != nil && walker.analyzer.canShare(held, shown, shown) &&
		(lent.isHeldByResult() || lent.effect.kept.isGuessed() && !walker.analyzer.canStrangerBreak(shown))
}

// heldAs is the type under which a callee holds an argument, or nil when it is not
// known.
func (walker *ownershipWalker) heldAs(lent *lentArgument) *shape {
	if lent.declared == nil && lent.parameter == thisKeyword && lent.isHeldByResult() {
		return walker.analyzer.receiverType(lent.effect.kept.node)
	}

	return lent.declared
}

// isHeldByResult reports whether only the result of the call holds an argument
// afterwards: a function that captured it.
func (lent *lentArgument) isHeldByResult() bool {
	return lent.effect.kept != nil && lent.effect.kept.node != nil && lent.effect.escaped == nil &&
		lent.effect.returned && lent.effect.enclosed
}

// staysLent records the place that an argument can have after a call, for the holders that keep the
// value, so that a later change through a weaker type is reported.
func (walker *ownershipWalker) staysLent(
	node *shimast.Node, record *moveRecord, given []*holder, lent *lentArgument,
) {
	stays := slices.DeleteFunc(slices.Clone(lent.holders), func(current *holder) bool {
		return slices.Contains(given, current)
	})

	if len(stays) > settings.EmptyLength {
		walker.lends = true
		walker.places(stays, placedValue{
			declared: walker.heldAs(lent), at: record.at, from: record.at, into: record.into, lent: true, written: "",
		})
	}

	walker.startsStrangely(node, slices.DeleteFunc(stays, func(current *holder) bool {
		return !walker.isLentOnly(lent, current)
	}), lent)
}

// effectsOfOther are the effects of a function that only has the name of the member
// that is called. Where TypeScript refuses its object as the receiver, it is one of the
// functions that nobody can name.
func (analyzer *Analyzer) effectsOfOther(member memberFunction, receiver *shimchecker.Type) *functionEffects {
	effects := analyzer.effectsBehind(member)
	if !analyzer.isRefusedAs(member, receiver) {
		return effects
	}

	return effects.storedElsewhere()
}

// acceptedMembers are the functions that every object with the name of a member can have,
// without those that are refused as a receiver. A program asks at each of its calls.
func (analyzer *Analyzer) acceptedMembers(key memberKey, receiver *shimchecker.Type) []memberFunction {
	index := analyzer.memberIndex()

	asked := askedMember{key: key, ofArray: analyzer.isArrayReceiver(receiver), receiver: receiver}

	accepted, found := index.accepted[asked]
	if !found {
		accepted = slices.DeleteFunc(slices.Clone(analyzer.candidatesFor(key, receiver).always),
			func(member memberFunction) bool { return analyzer.isRefusedAs(member, receiver) })
		index.accepted[asked] = accepted
	}

	return accepted
}

// refusesStore reports whether acceptedMembers leaves a function out, when one with the
// effects keeps an argument.
func (analyzer *Analyzer) refusesStore(
	effects *functionEffects, key memberKey, receiver *shimchecker.Type,
) bool {
	return effects.stores() &&
		len(analyzer.acceptedMembers(key, receiver)) < len(analyzer.candidatesFor(key, receiver).always)
}

// stores reports whether a body is seen to keep an argument: only then it matters whether
// the type of the receiver shows the function (storedElsewhere).
func (effects *functionEffects) stores() bool {
	return effects.further.storesInSight() || slices.ContainsFunc(effects.parameters, parameterEffect.storesInSight)
}

func (effect parameterEffect) storesInSight() bool {
	return effect.kept != nil && !effect.kept.isGuessed() || effect.escaped != nil && !effect.escaped.isGuessed()
}

// storedElsewhere are the effects of a function that the type of the receiver does not show.
func (effects *functionEffects) storedElsewhere() *functionEffects {
	result := effects.copied()
	result.further = result.further.storedElsewhere()

	for index := range result.parameters {
		result.parameters[index] = result.parameters[index].storedElsewhere()
	}

	return result
}

// isRefusedAs reports whether TypeScript refuses the object that a function is written
// in where the receiver stands, and each object of a class that inherits the function.
func (analyzer *Analyzer) isRefusedAs(member memberFunction, receiver *shimchecker.Type) bool {
	owner := ownerOf(member)
	if owner == nil || !isClass(owner) || receiver == nil || member.into != nil {
		return false
	}

	asked := refusedOwner{owner: owner, receiver: receiver}

	known, found := analyzer.refused[asked]
	if !found {
		owners := append([]*shimast.Node{owner}, analyzer.memberIndex().subclasses[owner]...)
		known = !slices.ContainsFunc(owners, func(class *shimast.Node) bool {
			return analyzer.checker.IsTypeAssignableTo(analyzer.typeOfOwner(class), receiver)
		})
		analyzer.refused[asked] = known
	}

	return known
}

// storedElsewhere is an effect whose place is one of a function that the type of the
// receiver does not show.
func (effect parameterEffect) storedElsewhere() parameterEffect {
	effect.kept, effect.escaped = effect.kept.outOfSight(), effect.escaped.outOfSight()

	return effect
}

func (place *keptPlace) outOfSight() *keptPlace {
	if place == nil || place.node == nil {
		return place
	}

	return &keptPlace{file: place.file, node: place.node, unproven: place.unproven, elsewhere: true}
}
