package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// The language and the standard library run code of the project without a call
// that shows it: the conversion of an object to a text runs its toString, a
// loop runs its iterator, JSON its toJSON. The type of a value is no proof that
// it has none: a class that extends Date has the type Date, TypeScript compares
// types by their structure, and an assertion gives any type. So the names
// decide, as for a call of a member (effectsOfMember): every function of the
// project that stands under a name the language or the library uses there can
// run. A value that TypeScript calls a number, a text or a boolean, and an
// object the library made in place, have only the members of the library: there
// a function runs only when the project put it into an object of the library
// (onlyPlaced), such as String.prototype.
//
// The names are the well-known symbols and the names the abstract operations
// of the language read (ECMAScript 2026, https://tc39.es/ecma262/2026/):
//   - ToPrimitive, OrdinaryToPrimitive, ToPropertyKey, Array.prototype.join,
//     Object.prototype.toString, Error.prototype.toString,
//     get RegExp.prototype.flags: conversionNames and conversionGetters;
//   - GetIterator, IteratorNext, IteratorClose, IteratorComplete,
//     IteratorValue: iteratorNames, nextNames and stepGetters;
//   - GetSetRecord: setNames; PromiseResolve: promiseNames;
//   - SerializeJSONProperty: toJSON; InstanceofOperator: hasInstance;
//   - IsConcatSpreadable; ArraySpeciesCreate and SpeciesConstructor: species;
//   - GetMethod in the methods of a text, RegExpExec: matchNames.

const (
	iteratorSymbol      = symbolNameSign + "iterator"
	asyncIteratorSymbol = symbolNameSign + "asyncIterator"
	speciesSymbol       = symbolNameSign + "species"
	hasInstanceSymbol   = symbolNameSign + "hasInstance"
	spreadableSymbol    = symbolNameSign + "isConcatSpreadable"
	lengthName          = "length"
	sizeName            = "size"
	thenName            = "then"
	constructorMember   = "constructor"
	// toTextMethod is the method JSON.stringify runs of an object.
	toTextMethod = "toJSON"
	// joinMethod is the method that converting an array to a string runs.
	joinMethod = "join"
	// convertMethod is the method that converting another object to a text runs.
	convertMethod = "toString"
	// localeTextMethod is the method that converting an array for a reader runs.
	localeTextMethod = "toLocaleString"
	// isoStringMethod is the method of a Date that toJSON runs.
	isoStringMethod = "toISOString"
)

func conversionNames() []string {
	return []string{
		symbolNameSign + "toPrimitive", convertMethod, valueOfMethod, localeTextMethod, isoStringMethod, joinMethod,
	}
}

func conversionGetters() []string {
	return append(flagGetters(),
		symbolNameSign+"toStringTag", nameMember, "message", lengthName, constructorMember, "source", flagsName)
}

// flagsName is the getter of a regular expression that reads flagGetters.
const flagsName = "flags"

func flagGetters() []string {
	return []string{
		"hasIndices", "global", "ignoreCase", "multiline", "dotAll", "unicode", "unicodeSets", "sticky",
	}
}

func iteratorNames() []string { return []string{iteratorSymbol, asyncIteratorSymbol} }

func nextNames() []string { return []string{"next", returnMember, "throw"} }

func stepGetters() []string { return []string{"done", valueName, lengthName} }

func setNames() []string { return []string{hasMethod, keysMethod, sizeName} }

func promiseNames() []string { return []string{thenName, "catch", "finally"} }

func matchNames() []string {
	return []string{
		symbolNameSign + matchMethod, symbolNameSign + matchAllMethod, symbolNameSign + replaceMethod,
		symbolNameSign + searchMethod, symbolNameSign + "split", execMethod,
	}
}

func matchGetters() []string { return append(flagGetters(), flagsName, lastIndexField, "source") }

// runMembers are the functions of the project that the library can run for a
// key of one of its kinds.
func (analyzer *Analyzer) runMembers(key memberKey) []memberFunction {
	index := analyzer.memberIndex()

	known, found := index.runs[key]
	if !found {
		named := index.membersOfRun(memberKey{name: key.name, kind: key.kind.run()})
		if len(named) == settings.EmptyLength && key.name != anyName {
			// Behind each such name are the same functions: those under a name that is not known.
			known = analyzer.runMembers(memberKey{name: anyName, kind: key.kind})
		} else {
			known = index.allRun(key, named)
		}

		index.runs[key] = known
	}

	return known
}

// allRun adds the functions under a name that is not known to those that a key names.
func (index *memberIndex) allRun(key memberKey, named []memberFunction) []memberFunction {
	if key.kind.run() == generatorMember {
		// A step runs the body of a generator, never what an object has under a name.
		return named
	}

	members := slices.Concat(named,
		index.functions[memberKey{name: anyName, kind: calledMember}],
		index.functions[memberKey{name: anyName, kind: getterMember}])
	if key.kind&onlyPlaced != noFlags || key.kind.run() == placedMember || key.kind.run() == streamMember {
		members = slices.DeleteFunc(members, func(member memberFunction) bool { return !index.reachesLibrary(member) })
	}

	members = slices.DeleteFunc(members, func(member memberFunction) bool {
		return member.text && index.runsUnderSymbol(key.kind) || key.kind&onlyShown != noFlags && member.isConcealed()
	})

	return distinct(members)
}

// distinct leaves each member out that is there twice. A function that is put
// into several objects stays once for each kind of place.
func distinct(members []memberFunction) []memberFunction {
	seen := map[memberFunction]bool{}

	return slices.DeleteFunc(members, func(member memberFunction) bool {
		found := seen[member]
		seen[member] = true

		return found
	})
}

func (index *memberIndex) membersOfRun(key memberKey) []memberFunction {
	if members, listed := index.namedRuns(key.name)[key.kind]; listed {
		return members()
	}

	return nil
}

// namedRuns are the members behind each kind of run.
func (index *memberIndex) namedRuns(name string) map[memberKind]func() []memberFunction {
	either := func(called, read []string) func() []memberFunction {
		return func() []memberFunction { return append(index.callable(called...), index.getters(read...)...) }
	}

	return map[memberKind]func() []memberFunction{
		libraryMember: either([]string{name}, nil),
		placedMember:  either([]string{name}, nil),
		convertedMember: func() []memberFunction {
			// The text of an array is that of its elements.
			return append(either(conversionNames(), conversionGetters())(), index.numbered()...)
		},
		iteratorMember: either(iteratorNames(), nil),
		nextMember: func() []memberFunction {
			return append(index.steps(), index.getters(stepGetters()...)...)
		},
		generatorMember: func() []memberFunction {
			members := make([]memberFunction, settings.EmptyLength, len(index.generators))
			for _, generator := range index.generators {
				members = append(members, projectMember(generator))
			}

			return members
		},
		elementsMember: func() []memberFunction { return append(index.numbered(), index.getters(lengthName)...) },
		readMember:     func() []memberFunction { return slices.Clone(index.kinds[getterMember]) },
		writeMember:    func() []memberFunction { return slices.Clone(index.kinds[setterMember]) },
		jsonMember:     either([]string{toTextMethod}, nil),
		promiseMember: func() []memberFunction {
			return append(index.callable(promiseNames()...), index.resolvers()...)
		},
		listMember:     index.ofList,
		globalMember:   either(nil, []string{name}),
		flagsMember:    either(nil, flagGetters()),
		stackMember:    either([]string{"prepareStackTrace"}, []string{nameMember, "message"}),
		streamMember:   either([]string{"write"}, nil),
		setMember:      either(setNames(), nil),
		matchMember:    either(matchNames(), matchGetters()),
		instanceMember: either([]string{hasInstanceSymbol}, []string{"prototype"}),
		spreadableMember: func() []memberFunction {
			return append(index.getters(spreadableSymbol, lengthName), index.numbered()...)
		},
		speciesMember: index.species,
	}
}

// callable are the functions that the library runs when it calls a member
// under one of the names. A value whose type cannot be called makes the call
// fail, unless a function of the project can have such a type (hidesFunctions).
func (index *memberIndex) callable(names ...string) []memberFunction {
	var found []memberFunction

	for _, name := range names {
		for _, member := range index.functions[memberKey{name: name, kind: calledMember}] {
			if !member.uncallable || index.callsHidden() {
				found = append(found, member)
			}
		}
	}

	return append(found, index.getters(names...)...)
}

func (index *memberIndex) getters(names ...string) []memberFunction {
	var found []memberFunction
	for _, name := range names {
		found = append(found, index.functions[memberKey{name: name, kind: getterMember}]...)
	}

	return found
}

// steps are the functions that go on with an iterator. One of a class that
// iterates nothing is never reached by a loop: that takes an iterator of the
// project, a class that extends one of the library, or a function put into an
// object of the library.
func (index *memberIndex) steps() []memberFunction {
	own := index.givesIterators()

	return slices.DeleteFunc(index.callable(nextNames()...), func(member memberFunction) bool {
		return !own && !member.inherits && !index.reachesLibrary(member)
	})
}

// reachesLibrary reports whether a function can stand in an object that the
// library made, without a class that extends one of the library.
func (index *memberIndex) reachesLibrary(member memberFunction) bool {
	return member.placed || index.movesInto(member) || member.isConcealed() && index.fillsLibrary() ||
		member.written && (member.into == nil || index.fromLibrary(member.into))
}

// resolvers are the functions that the static methods of Promise run to make a
// promise of each value: resolve of a class that extends Promise, or one put in
// the place of Promise.resolve.
func (index *memberIndex) resolvers() []memberFunction {
	return slices.DeleteFunc(index.callable("resolve"), func(member memberFunction) bool {
		return !member.inherits && !index.reachesLibrary(member)
	})
}

// ofList are the getters that can belong to an array: of its elements, and any
// other one of a class that extends Array, one the project defines for an
// object of the library, or one behind an assertion.
func (index *memberIndex) ofList() []memberFunction {
	return slices.DeleteFunc(slices.Clone(index.kinds[getterMember]), func(member memberFunction) bool {
		return !index.disguised && !index.standsInArray(member)
	})
}

// numbered are the getters of the elements of an array.
func (index *memberIndex) numbered() []memberFunction {
	var found []memberFunction

	for _, name := range index.names {
		if name != anyName && isNumbered(name) {
			found = append(found, index.getters(name)...)
		}
	}

	return found
}

// species are the constructors the library runs for the result of a method:
// of the classes that extend one of the library, and whatever a member of the
// project names instead of them.
func (index *memberIndex) species() []memberFunction {
	found := slices.Clone(index.inheriting)
	if named := index.callable(speciesSymbol, constructorMember); len(named) > settings.EmptyLength {
		unknown := unknownMember()
		unknown.placed = slices.ContainsFunc(named, index.reachesLibrary)
		found = append(found, unknown)
	}

	return found
}

// disturbedByLibrary is what the code of the project does that the language or
// the library runs for some values. What it does to a value it gets stands in
// the receiver.
func (analyzer *Analyzer) disturbedByLibrary(values []*shimast.Node, kinds ...memberKind) disturbance {
	result := noDisturbance()

	for _, kind := range analyzer.kindsRunFor(values, kinds) {
		disturbed := analyzer.disturbanceByName(
			analyzer.shownFor(memberKey{name: anyName, kind: kind}, analyzer.typesOfValues(values)...))
		disturbed.others = disturbed.others || disturbed.hands && kind.givesValues()
		result = result.joined(&disturbed)
	}

	if slices.Contains(kinds, readMember) && slices.ContainsFunc(values, analyzer.readsBrought) {
		unknown := anyDisturbance()
		result = result.joined(&unknown)
	}

	if result.closes && slices.ContainsFunc(values, analyzer.holdsMembers) {
		result.others = true
	}

	result.receiver = result.receiver.joined(result.from(settings.FirstElement))

	return result
}

// kindsRunFor are the kinds that can run a function of the project for one of
// some values. What the library made in place, and a value that is no object,
// have only the functions put into an object of the library, and the conversion
// of a value that is no object runs none (ECMAScript, ToPrimitive).
func (analyzer *Analyzer) kindsRunFor(values []*shimast.Node, kinds []memberKind) []memberKind {
	objects := slices.DeleteFunc(slices.Clone(values), func(value *shimast.Node) bool {
		return !analyzer.canBeObject(value)
	})
	if !all(objects, analyzer.isMadeInPlace) {
		return kinds
	}

	run := slices.Clone(kinds)

	switch {
	case len(values) == settings.EmptyLength:
		return nil
	case len(objects) == settings.EmptyLength:
		run = slices.DeleteFunc(run, func(kind memberKind) bool {
			return kind == convertedMember || kind == readMember || kind == elementsMember
		})
	default:
	}

	for index := range run {
		run[index] |= onlyPlaced
	}

	return run
}

// isMadeInPlace reports whether a value has only the members the library gave it.
func (analyzer *Analyzer) isMadeInPlace(value *shimast.Node) bool {
	if isAssignedPattern(value) || inAssignmentPattern(value) {
		// ({ name } = value): a pattern looks like a literal and reads another value.
		return false
	}

	return analyzer.runsNothing(value) || analyzer.functionValue(value) != nil && !analyzer.returnsObject(value)
}

// givesValues reports whether the members of a kind can get a value the project
// made, which can be a function: an element of a set, the value a setter gets,
// the one that instanceof asks about.
func (kind memberKind) givesValues() bool {
	return slices.Contains(
		[]memberKind{setMember, matchMember, instanceMember, writeMember, speciesMember, proxyMember}, kind.run())
}

// canBeObject reports whether a value can be an object: its own type says so,
// or that of the value an assertion hides.
func (analyzer *Analyzer) canBeObject(value *shimast.Node) bool {
	if isSpread(value) {
		return analyzer.holdsReferences(value.Expression()) || analyzer.hidesType(value.Expression()) ||
			analyzer.holdsReferences(skipOuter(value.Expression()))
	}

	return analyzer.isReference(value) || analyzer.hidesObject(value) || analyzer.isReference(skipOuter(value))
}

// madeByLibrary reports whether a type is that of an object of the standard
// library that runs no function of the project by itself, and whose parts are
// such objects, too, or no objects.
func (analyzer *Analyzer) madeByLibrary(current *shimchecker.Type) bool {
	return analyzer.newTypeSearch().isMadeByLibrary(current)
}

// isMadeByLibrary searches a type that can be a part of itself, as in
// type Json = string | Json[]. The answer for a type without an end is no.
func (search *typeSearch) isMadeByLibrary(current *shimchecker.Type) bool {
	analyzer := search.analyzer

	if current == nil || search.isEndless() {
		return false
	}

	if search.seen[current] {
		return true
	}

	search.enter(current)

	switch {
	case current.Flags()&shimchecker.TypeFlagsNever != noFlags:
		// An assertion can give every value this type.
		return false
	case !analyzer.isReferenceType(current):
		return true
	case current.Flags()&shimchecker.TypeFlagsUnionOrIntersection != noFlags:
		return all(current.Types(), search.isMadeByLibrary)
	case current.Flags()&shimchecker.TypeFlagsObject == noFlags || !analyzer.isLibraryObject(current):
		return false
	default:
		return all(analyzer.typeArguments(current), search.isMadeByLibrary)
	}
}

// isLibraryObject reports whether a type is an array or an interface of the
// standard library for objects only the library makes.
func (analyzer *Analyzer) isLibraryObject(current *shimchecker.Type) bool {
	symbol := current.Symbol()

	return analyzer.isArrayLike(current) || inStandardLibrary(symbol) &&
		symbol.Flags()&shimast.SymbolFlagsInterface != noFlags && !slices.Contains(sharedInterfaces(), symbol.Name()) &&
		!analyzer.isCallableType(current)
}

// sharedInterfaces are the interfaces of the standard library that objects of
// the project are meant to have.
func sharedInterfaces() []string {
	return append(runningOwners(),
		iterableName, iterableIteratorName, asyncIterableName, asyncIterableIteratorName, "AsyncIteratorObject",
		arrayLikeName, promiseLikeName, "ReadonlySetLike", objectTypeName)
}

// inStandardLibrary reports whether a symbol is declared only in the standard
// library.
func inStandardLibrary(symbol *shimast.Symbol) bool {
	return symbol != nil && len(symbol.Declarations()) > settings.EmptyLength &&
		all(symbol.Declarations(), isStandardDeclaration)
}

// holdsMembers reports whether the outermost function around a node has a
// function written into a member of an object or a class. Only then can code
// that the library runs there write a variable of a function around the node:
// everywhere else the variable belongs to the object that has the function,
// and what a call does to that object stands in its receiver (changesOwner).
func (analyzer *Analyzer) holdsMembers(node *shimast.Node) bool {
	outermost := outermostFunction(node)
	if outermost == nil {
		return false
	}

	index := analyzer.memberIndex()
	if _, known := index.holders[outermost]; !known {
		index.holders[outermost] = outermost.ForEachChild(analyzer.isOrHoldsMember)
	}

	return index.holders[outermost]
}

func outermostFunction(node *shimast.Node) *shimast.Node {
	var outermost *shimast.Node

	for current := node; current != nil; current = current.Parent {
		if shimast.IsFunctionLike(current) {
			outermost = current
		}
	}

	return outermost
}

func (analyzer *Analyzer) isOrHoldsMember(node *shimast.Node) bool {
	_, runs := analyzer.declaredFunction(node)
	_, known := analyzer.nameWrittenIn(node)
	value := writtenInitializer(node)

	return runs && (value == nil ||
		!isLiteralValue(value) && (known || analyzer.holdsFunction(value) || analyzer.canBeObject(value))) ||
		node.ForEachChild(analyzer.isOrHoldsMember)
}

// collectDisguise finds an assertion that gives a function a type that cannot
// be called, or an object of the project the type of an object of the library,
// also as a part of such an object.
func (analyzer *Analyzer) collectDisguise(assertion *shimast.Node) {
	inner := analyzer.checker.GetTypeAtLocation(skipOuter(assertion))
	outer := analyzer.checker.GetTypeAtLocation(assertion)

	if inner == nil || outer == nil || inner.Flags()&shimchecker.TypeFlagsObject == noFlags ||
		!analyzer.isReferenceType(outer) {
		return
	}

	if analyzer.isCallableType(inner) && !analyzer.canTypeBeCalled(outer) || analyzer.hidesProjectObject(inner, outer) {
		analyzer.effects.members.disguised = true
	}
}

// hidesProjectObject reports whether an assertion from one type to another
// gives an object of the project, or a part of an object, the type of an
// object of the library.
func (analyzer *Analyzer) hidesProjectObject(inner, outer *shimchecker.Type) bool {
	return analyzer.madeByLibrary(outer) && !analyzer.madeByLibrary(inner) ||
		outer.Flags()&shimchecker.TypeFlagsObject != noFlags && analyzer.isLibraryObject(outer) &&
			!analyzer.isLibraryObject(inner)
}

// replacesMethod reports whether the method a callee names can be one the
// project puts in the place of that of the library.
func (analyzer *Analyzer) replacesMethod(callee *shimast.Node) bool {
	name, known := analyzer.accessedName(callee)

	return !known || analyzer.methodOverridden(name)
}

// methodOverridden reports whether a method of an array can be another one than
// that of the library: a class that extends Array has its own, or one is put
// into an array.
func (analyzer *Analyzer) methodOverridden(name string) bool {
	index := analyzer.memberIndex()

	return slices.ContainsFunc(index.callable(name), func(member memberFunction) bool {
		return index.disguised || member.inherits || member.placed
	})
}
