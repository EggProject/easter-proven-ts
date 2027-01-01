package analyze

import (
	"slices"
	"strings"
	"sync"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// memberKind is what runs a member function: a call, a read or a write.
type memberKind int

const (
	calledMember memberKind = iota
	getterMember
	setterMember
	// The kinds below are the code of the project that the language or the
	// standard library runs (runMembers): a call of a member under one name, the
	// same where only a function put into an object of the library counts, and
	// all members that an operation can run.
	libraryMember
	placedMember
	convertedMember
	iteratorMember
	nextMember
	// generatorMember is a generator, whose body a step of its iterator runs.
	generatorMember
	elementsMember
	readMember
	writeMember
	jsonMember
	promiseMember
	setMember
	matchMember
	instanceMember
	spreadableMember
	speciesMember
	// proxyMember is a member that only a Proxy runs.
	proxyMember
	// listMember is a getter that can belong to an array.
	listMember
	// flagsMember is what reading the flags of a regular expression runs, and
	// stackMember what making the stack of an error runs.
	flagsMember
	stackMember
	// streamMember is what the console runs to write a line.
	streamMember
	// globalMember is the getter behind a name of the global object.
	globalMember
	// detachedMember is any function of the project that can be called on an
	// object it is not a member of (detachedReceiver).
	detachedMember
)

// onlyPlaced, joined to one of the kinds above, leaves out the members that
// cannot stand in an object the library made.
const onlyPlaced memberKind = 1 << 8

// onlyShown, joined to one of the kinds above, leaves out the concealed functions, because
// none of them can run for the object in question (shownFor).
const onlyShown memberKind = 1 << 9

// run is a kind without what is joined to it.
func (kind memberKind) run() memberKind { return kind &^ (onlyPlaced | onlyShown) }

// isRunByLibrary reports whether the language or the standard library runs the
// members of a kind.
func (kind memberKind) isRunByLibrary() bool { return kind >= libraryMember }

// memberKey is what an expression shows of the member it runs.
type memberKey struct {
	name string
	kind memberKind
}

// anyName is the key of a function that a member of any name can run,
// because the name it is written under is not known.
const anyName = ""

// memberFunction is a function of the project that a member runs.
type memberFunction struct {
	// declaration is the function, or nil when the member gets a value that
	// is not a function written in the project under a name.
	declaration *shimast.Node
	// owner is the class or the object literal that a value nobody knows is written
	// in, or nil.
	owner *shimast.Node
	// into is the type of the object that the project puts the function into, or nil
	// when any object can have it.
	into *shimchecker.Type
	// object is the object that the project puts the function into, or nil when it is not
	// known which one it is (knownObject).
	object *shimast.Node
	// given marks a member that code outside the project can replace because it
	// got the object: the project has lost that object with all it holds, so
	// for the question who holds a value the member does not count. The value a
	// trap of a Proxy gives counts through the trap in the same way.
	given bool
	// trap marks a trap of a Proxy, or every trap of a handler that does not
	// show its functions when there is no declaration.
	trap bool
	// uncallable is set when the type of the value the member gets cannot be
	// called.
	uncallable bool
	// placed is set when the function is put into an object of the standard
	// library, or one whose type is hidden.
	placed bool
	// written is set when a function is put into an object that is not proven to
	// be one of the project (isOwnPlace). Its type does not prove that: an
	// object of the library fits every type whose members it has.
	written bool
	// inherits is set for a member of a class that extends one from outside the
	// project.
	inherits bool
	// unnamed is set when the project puts the function into an object under a name that
	// is not known, and text when that name is no symbol (unnamedwrites.go).
	unnamed bool
	text    bool
}

// unknownMember is a function nobody knows in the place of a member.
func unknownMember() memberFunction { return projectMember(nil) }

// projectMember is a function of the project in the place of a member, or one
// nobody knows when it is nil.
func projectMember(declaration *shimast.Node) memberFunction {
	return memberFunction{
		declaration: declaration, given: false, trap: false, uncallable: false, placed: false,
		written: false, inherits: false, owner: nil, into: nil, object: nil, unnamed: false, text: false,
	}
}

// givenMember is a function that the project gives the standard library.
func givenMember() memberFunction {
	member := unknownMember()
	member.given = true

	return member
}

// trapMember is a trap of a Proxy, or one nobody knows when it is nil.
func trapMember(declaration *shimast.Node) memberFunction {
	member := projectMember(declaration)
	member.trap = true

	return member
}

// memberIndex are the functions of the project that a member can run, in the
// order of the files.
type memberIndex struct {
	functions map[memberKey][]memberFunction
	// owners are the first two objects, or places outside of one, that have a member with a
	// name (isCopied).
	owners map[string][]*shimast.Node
	// concealed are the writes that count only when a function can have a type that
	// cannot be called (collectConcealed).
	concealed []concealedWrite
	// taking remembers which objects get members of others (takesMembers), and concealedFor
	// for which types a concealed function can run (runsConcealed).
	taking       map[*shimast.Node]bool
	concealedFor map[concealedRun]bool
	// concealedIn remembers which types can have a concealed function by a copy (canGetConcealed).
	concealedIn map[*shimchecker.Type]bool
	// replacedGlobals remembers which names of the global object can hold a function of the project
	// (replacesGlobal), fillsGlobal says whether a copy can bring a concealed one there, and
	// copiesIntoGlobal whether one can bring any other there.
	replacedGlobals  map[string]bool
	fillsGlobal      func() bool
	copiesIntoGlobal func() bool
	// kinds are the same functions by what runs them.
	kinds map[memberKind][]memberFunction
	// reached are the transfers that can bring a concealed function into another object, and
	// fillsLibrary reports whether one is of the library (concealedwrites.go).
	reached      func() []transfer
	fillsLibrary func() bool
	// subclasses are the classes of the project that extend a class, also
	// through another class.
	subclasses map[*shimast.Node][]*shimast.Node
	// bases are the classes that have subclasses, and importers the blocks of the namespaces
	// that give a member of another one as their own, in the order of the files (isTakenAs).
	bases     []*shimast.Node
	importers []*shimast.Node
	// declared are the functions a class declares.
	declared map[*shimast.Node]map[memberKey]*shimast.Node
	// names are the names of the members, in the order they are found.
	names []string
	// runs are the functions the library can run, by the kind (runMembers).
	runs map[memberKey][]memberFunction
	// inheriting are the constructors of the classes that extend one from
	// outside the project, or the class where it has only fields.
	inheriting []memberFunction
	// holders are the outermost functions looked at, and whether a member is
	// written in them.
	holders map[*shimast.Node]bool
	// narrowed are the names a type guard gives another type without a proof
	// (collectNarrowed).
	narrowed map[*shimast.Symbol]bool
	// misled are those a type predicate narrows that is not proven.
	misled map[*shimast.Symbol]bool
	// loose are the objects whose members other objects can get (collectLoose).
	loose map[*shimast.Symbol]bool
	// named remembers the functions behind a member with a name.
	named map[askedMember][]memberFunction
	// behind are the same functions by what decides whether they count.
	behind map[askedMember]*namedFunctions
	// accepted are those of the functions in every object that TypeScript accepts as the
	// receiver of a type (acceptedMembers), and exports the answers of exporters.
	accepted map[askedMember][]memberFunction
	exports  map[string][]*shimast.Node
	// replaced are the names under which code that is not visible can write a member
	// after its object was made (collectCrossing).
	replaced map[string]bool
	// writtenInto are the functions that the project writes into an object after it was
	// made, for each name that they can have there.
	writtenInto map[string][]memberFunction
	// crossed are the types that were searched because an object of them crosses
	// the border to code that is not visible.
	crossed map[crossing]bool
	// namesThis has the functions that name their this, taken the members that
	// are read as a value, and detached remembers which of the first ones are
	// among the second ones (isDetached).
	namesThis map[*shimast.Node]bool
	taken     map[takenMember]bool
	detached  map[*shimast.Node]bool
	// copied gives the getters that copying the fields of an object runs
	// (collectCopiedGetters).
	copied func() []memberFunction
	// brought are the types of the objects that code outside the project made, by
	// the members that hold a value: a getter of that code can be behind each
	// (broughtgetters.go). searched are the types the search has met, and
	// readsBrought remembers for a type whether it fits one.
	brought      map[string][]*shimchecker.Type
	searched     map[*shimchecker.Type]bool
	readsBrought map[*shimchecker.Type]bool
	// searchedForFunctions are the types that bringsIn has searched.
	searchedForFunctions map[*shimchecker.Type]bool
	// callsHidden reports whether a function can have a type that cannot be
	// called (hidesFunctions).
	callsHidden func() bool
	// foreign are the declarations with members that are no class and no object
	// literal of the project, by the names of their members (collectForeign), and
	// behindClass remembers what foreignMembers found.
	foreign     func() map[string][]*shimast.Node
	behindClass map[foreignKey][]memberFunction
	// claimed are the classes whose type an assertion gives an object, or nil for
	// the type any, by what the object is (collectClaimed).
	claimed map[*shimast.Symbol][]*shimast.Node
	// unseen are the types of objects that do not show who made the object, by
	// the names of their members (collectUnseen), and fromAny those that a value
	// of the type any gets.
	unseen  map[string][]*shimchecker.Type
	fromAny func() map[string][]*shimchecker.Type
	// promised are the types that type predicates without a proof give, and
	// untyped those that values of the type any get where they stand.
	promised []*shimchecker.Type
	untyped  func() []*shimchecker.Type
	// parseReplaced says that JSON.parse can be a function of the project.
	parseReplaced func() bool
	// retyped are the assertions that TypeScript would not accept as they are. fitted
	// remembers what the comparisons of a type need (acceptedtypes.go), and underType and
	// untypedAs the answers of isSeenAs and isUntyped.
	retyped   []retyping
	fitted    map[*shimchecker.Type]*fittedType
	underType map[typePair]bool
	untypedAs map[*shimchecker.Type]bool
	// fromLibrary reports whether an object that is written into can be one of the
	// library, by its type.
	fromLibrary func(into *shimchecker.Type) bool
	// rebased are the classes that can get another prototype (rebasings): super(...) then
	// runs another constructor. A nil class stands for one that is not known.
	rebased map[*shimast.Node]bool
	// errorClasses are the types of the errors the project declares.
	errorClasses []*shimchecker.Type
	// typedCalls are the calls that show only the type of the function they run.
	typedCalls []*shimast.Node
	// thisUsers are the functions of namesThis in the order of the files.
	thisUsers []*shimast.Node
	// rebasings are the places where the project gives an object another prototype.
	rebasings []rebasing
	// transfers are the calls that copy members (concealedwrites.go).
	transfers []transfer
	// generators are the generators of the project.
	generators []*shimast.Node
	// stepped is the answer of anyGeneratorEffect, or nil.
	stepped *parameterEffect
	// testers are the answer of askingTesters.
	testers []memberFunction
	// runners are the types of what the library makes that runs functions of the project later.
	runners []*shimchecker.Type
	// iterators are the types of the classes that extend Iterator of the library.
	iterators []*shimchecker.Type
	// disguised is set when an assertion hides a function, or an object of the
	// project, under the type of an object of the library (collectDisguise).
	disguised bool
	// elementNarrowed is set when a type guard gives an element another type
	// without a proof.
	elementNarrowed bool
	// givesErrors is set when code outside the project gets a caught error.
	givesErrors bool
	// bringsFunctions is set when the project gets a function from outside.
	bringsFunctions bool
	// hidesRunners is set when one of the runners can have a type that shows nothing.
	hidesRunners bool
	// sends is set when code outside the project gets an object of the project.
	sends bool
	// bringsAll is set when the types in searched were too many or too
	// large to end the search.
	bringsAll bool
	// bringsUnknown is set when code outside the project gives a value whose
	// type does not show what it is: a member of it can be a getter.
	bringsUnknown bool
	// complete is set when every file has been read: before that, a write of a member can
	// still come.
	complete bool
	// copies is set when a call gives an object that was there before the members of
	// others (Object.assign).
	copies bool
	// retargets is set when Reflect.construct can give new.target another function.
	retargets bool
	// moves is set when the project gives an object the members of another one,
	// as its own or through the prototype (collectMove).
	moves bool
	// unmakesErrors is set when an object that can be an Error can get a prototype that is not
	// one of an Error: no name holds an Error for certain then. unmakesClasses is set when it can
	// be the prototype of a class, or the object that a constructor makes: new makes none then.
	unmakesErrors  bool
	unmakesClasses bool
}

// calledEffects is what a call of a function of the project does. The
// signature TypeScript resolves shows only the type of the callee, so the
// functions that can be its value decide: a name that always stands for one
// function runs that function, a member can be every member of the project
// that can be in its place, and any other value counts as a function whose
// body is not visible.
func (analyzer *Analyzer) calledEffects(node, declaration *shimast.Node) *functionEffects {
	if made := analyzer.constructionOf(node); made != nil {
		return analyzer.constructionEffects(made, declaration)
	}

	callee := calleeOf(node)
	if isMemberAccess(callee) && node.Kind == shimast.KindNewExpression {
		// The member can hold a class that extends the one of its type.
		return analyzer.valueEffects(declaration)
	}

	if isMemberAccess(callee) {
		return analyzer.memberEffects(callee, declaration)
	}

	if function := analyzer.functionValue(callee); function != nil {
		return analyzer.effectsOf(function)
	}

	return analyzer.valueEffects(declaration)
}

// namesClass reports whether an expression is the name of a class
// declaration, which always stands for that class.
func (analyzer *Analyzer) namesClass(callee *shimast.Node) bool {
	if callee.Kind != shimast.KindIdentifier {
		return false
	}

	symbol := analyzer.withoutAlias(analyzer.checker.GetSymbolAtLocation(callee))

	return symbol != nil && symbol.ValueDeclaration() != nil &&
		symbol.ValueDeclaration().Kind == shimast.KindClassDeclaration
}

// memberEffects is what a call of a member does. TypeScript resolves one
// member; at run time an override of it in a subclass can be in its place, and
// a member that only has its name.
func (analyzer *Analyzer) memberEffects(callee, declaration *shimast.Node) *functionEffects {
	name, known := analyzer.accessedName(callee)
	if !known || isNumbered(name) {
		// An element of an array is written by every method of the array, under
		// no name.
		effects := *analyzer.unknownEffects()

		return effects.withParameters(singleParameters(declaration))
	}

	if analyzer.namesVariable(callee) {
		return analyzer.valueEffects(declaration)
	}

	key := memberKey{name: name, kind: calledMember}
	receiver := analyzer.checker.GetTypeAtLocation(callee.Expression())
	holder := analyzer.knownObject(callee.Expression())

	if analyzer.namesClass(skipOuter(callee.Expression())) {
		// The name of a class always stands for that class.
		return analyzer.effectsOfMember(key, declaration, receiver, holder, nil)
	}

	return analyzer.effectsOfMember(key, declaration, receiver, holder, analyzer.foreignMembers(name, receiver))
}

// valueEffects are the effects of a function value: a method that is read from its
// object is one, too, and then its name shows none of the functions it can be.
func (analyzer *Analyzer) valueEffects(declaration *shimast.Node) *functionEffects {
	effects := analyzer.invisibleEffects(declaration)
	effects.guesses()

	return effects
}

// namesVariable reports whether a member is a variable of a namespace or of an
// imported module that does not always stand for one function: a function
// written there without the name of the member can take its place.
func (analyzer *Analyzer) namesVariable(callee *shimast.Node) bool {
	symbol := analyzer.withoutAlias(analyzer.checker.GetSymbolAtLocation(memberNameOf(callee)))

	return symbol != nil && symbol.ValueDeclaration() != nil &&
		(symbol.ValueDeclaration().Kind == shimast.KindVariableDeclaration ||
			symbol.ValueDeclaration().Kind == shimast.KindBindingElement) && analyzer.functionOfSymbol(symbol) == nil
}

// memberNameOf is the node that names the member an expression reads.
func memberNameOf(access *shimast.Node) *shimast.Node {
	if access.Kind == shimast.KindPropertyAccessExpression {
		return access.Name()
	}

	return skipOuter(access.AsElementAccessExpression().ArgumentExpression)
}

// effectsOfMember joins what the member TypeScript resolves, its overrides and
// every function with its name do (named); without a declaration it resolves
// none. foreign are the functions of objects that no class of the project made
// (foreignMembers), and holder is the object that has the member, or nil when it is not
// known (knownObject). Every call of the member gets the same result, so nobody may
// change it.
func (analyzer *Analyzer) effectsOfMember(
	key memberKey, declaration *shimast.Node, receiver *shimchecker.Type, holder *shimast.Node,
	foreign []memberFunction,
) *functionEffects {
	behind := analyzer.behindHolder(analyzer.candidatesFor(key, receiver), key.name, holder)
	asked := joinedKey{
		member: key, resolved: declaration, foreign: nil, holder: behind.holder, apart: behind.apart, byName: false,
		elsewhere: false, ofArray: analyzer.isArrayReceiver(receiver),
	}
	byName := asked
	byName.resolved, byName.holder = nil, nil
	shared := analyzer.effectsByName(byName, behind.always)

	refuses := analyzer.refusesStore(shared, key, receiver)
	ofReceiver := refuses || len(foreign)+len(behind.byType)+len(behind.inHolder) > settings.EmptyLength ||
		slices.Contains(libraryStores(), key.name)

	if ofReceiver || analyzer.isExported(key.name) {
		asked.foreign = receiver
	}

	if declaration == nil && !ofReceiver {
		return shared
	}

	return analyzer.effects.joinedOnce(asked, func() *functionEffects {
		result := noEffects(declaration)
		analyzer.includeResolved(result, key, declaration, receiver)

		others := analyzer.fittingMembers(behind.byType, receiver)

		if refuses {
			byName.elsewhere = true
			accepted := analyzer.acceptedMembers(key, receiver)
			others = slices.Concat(others, analyzer.memberIndex().without(behind, accepted))
		}

		result.include(analyzer.effectsByName(byName, behind.always))
		analyzer.includeOthers(result, others, receiver)
		analyzer.includeOthers(result, behind.inHolder, receiver)
		analyzer.includeForeign(result, foreign)
		analyzer.includeLibraryStore(result, key.name, receiver)
		analyzer.namePlacesOf(result, declaration)

		return result
	})
}

// namePlacesOf lets the effects of a call name the places of the member that TypeScript resolves,
// where another one does the same.
func (analyzer *Analyzer) namePlacesOf(result *functionEffects, declaration *shimast.Node) {
	if declaration != nil {
		result.namesPlacesOf(analyzer.effectsOf(declaration))
	}
}

func (analyzer *Analyzer) includeOthers(
	result *functionEffects, others []memberFunction, receiver *shimchecker.Type,
) {
	for _, member := range others {
		result.include(analyzer.effectsOfOther(member, receiver))
	}
}

// effectsByName joins what the functions do that a member with a name can run in
// every object. All members of that name share the result: joining the functions
// again for each of them takes the square of the time.
func (analyzer *Analyzer) effectsByName(asked joinedKey, functions []memberFunction) *functionEffects {
	return analyzer.effects.joinedOnce(asked, func() *functionEffects {
		result := noEffects(nil)

		for _, member := range functions {
			effects := analyzer.effectsBehind(member)
			if asked.elsewhere {
				effects = effects.storedElsewhere()
			}

			result.include(effects)
		}

		named := analyzer.disturbanceByName(asked.member)
		result.disturbed = result.disturbed.joined(&named)

		return result
	})
}

// includeResolved adds what the member does that TypeScript resolves, and the
// functions that stand in its place in the classes that extend its class.
func (analyzer *Analyzer) includeResolved(
	result *functionEffects, key memberKey, declaration *shimast.Node, receiver *shimchecker.Type,
) {
	if declaration == nil {
		return
	}

	result.include(analyzer.effectsOf(declaration))

	if analyzer.isExportedAs(key.name, receiver) {
		result.guesses()
	}

	class := classOfMember(declaration)
	if class == nil {
		return
	}

	index := analyzer.memberIndex()
	for _, class := range index.subclasses[class] {
		if override := index.declared[class][key]; override != nil {
			result.include(analyzer.effectsOf(override))
		}
	}
}

// isExported reports whether a module or a namespace of the project gives something
// under a name: as an object it can stand behind a type with that member, and its
// variable shows only the type of the function.
func (analyzer *Analyzer) isExported(name string) bool {
	return len(analyzer.exporters(name)) > settings.EmptyLength
}

func (analyzer *Analyzer) exporters(name string) []*shimast.Node {
	index := analyzer.memberIndex()

	found, known := index.exports[name]
	if !known {
		found = slices.DeleteFunc(slices.Clone(index.foreign()[name]), func(declaration *shimast.Node) bool {
			return declaration.Kind != shimast.KindSourceFile && declaration.Kind != shimast.KindModuleDeclaration ||
				!analyzer.isProjectFile(sourceFileOf(declaration))
		})
		index.exports[name] = found
	}

	return found
}

// isExportedAs reports whether such a module or namespace can be the receiver of a call.
// Only a class shows which objects cannot stand behind it (standsBehind).
func (analyzer *Analyzer) isExportedAs(name string, receiver *shimchecker.Type) bool {
	return slices.ContainsFunc(analyzer.exporters(name), func(declaration *shimast.Node) bool {
		return receiver == nil || !analyzer.isOfClass(receiver) ||
			slices.ContainsFunc(analyzer.objectTypes(declaration), func(owner *shimchecker.Type) bool {
				return analyzer.standsBehind(owner, receiver)
			})
	})
}

// isNumbered reports whether a name is that of an element of an array.
func isNumbered(name string) bool {
	return strings.Trim(name, "0123456789") == ""
}

// classOfMember is the class a function is a member of: a method, or a
// function written into a field; nil for any other function.
func classOfMember(declaration *shimast.Node) *shimast.Node {
	member := declaration
	if !shimast.IsFunctionLike(member) {
		return nil
	}

	if placed := outerParent(member); placed.parent != nil && placed.parent.Kind == shimast.KindPropertyDeclaration {
		member = placed.parent
	}

	if member.Parent == nil || !isClass(member.Parent) {
		return nil
	}

	return member.Parent
}

// accessorEffects is what reading or writing a member runs: the accessors of
// the project that can be behind the name, or nil when there is none. An
// interface does not show whether a field is an accessor, so the name decides.
func (analyzer *Analyzer) accessorEffects(node *shimast.Node, name string, kind memberKind) *functionEffects {
	key := memberKey{name: name, kind: kind}
	behind := analyzer.disturbedByUnseenGetter(node, name, kind)

	if !analyzer.hasMember(key) && behind.changesNothing() {
		return nil
	}

	effects := analyzer.effectsOfMember(key, analyzer.declaredAccessor(node, name, kind),
		analyzer.checker.GetTypeAtLocation(node.Expression()), nil, nil)
	if behind.changesNothing() {
		return effects
	}

	result := effects.copied()
	result.disturbed = result.disturbed.joined(&behind)

	return result
}

// canBeGetter reports whether a getter can stand behind a member: it gives any object, also
// one that is in another member.
func (analyzer *Analyzer) canBeGetter(node *shimast.Node, name string) bool {
	unseen := analyzer.disturbedByUnseenGetter(node, name, getterMember)

	return analyzer.hasMember(memberKey{name: name, kind: getterMember}) || !unseen.changesNothing()
}

// disturbedByUnseenGetter is what a getter does that is not one of the project:
// one of code outside the project can do everything, and two of the library run
// code of the project: get RegExp.prototype.flags reads the other flags (ECMAScript),
// and the stack of an error is made by Error.prepareStackTrace (V8).
func (analyzer *Analyzer) disturbedByUnseenGetter(node *shimast.Node, name string, kind memberKind) disturbance {
	if kind != getterMember {
		return noDisturbance()
	}

	if analyzer.isBrought(node.Expression(), name) {
		return anyDisturbance()
	}

	runs, found := map[string]memberKind{flagsName: flagsMember, "stack": stackMember}[name]
	if !found {
		return noDisturbance()
	}

	return analyzer.disturbedByLibrary([]*shimast.Node{node.Expression()}, runs)
}

// disturbedByGlobal is what reading a name does that the project does not
// declare: a getter it defined for the global object can be behind it.
func (analyzer *Analyzer) disturbedByGlobal(name *shimast.Node) disturbance {
	if len(analyzer.memberIndex().getters(name.Text())) == settings.EmptyLength ||
		!shimast.IsExpressionNode(name) || !analyzer.isGlobalName(name) {
		return noDisturbance()
	}

	return analyzer.disturbanceByName(memberKey{name: name.Text(), kind: globalMember | onlyPlaced})
}

// isGlobalName reports whether a name can be one of the global object: nothing
// in the project gives it a value.
func (analyzer *Analyzer) isGlobalName(name *shimast.Node) bool {
	symbol := analyzer.valueSymbol(name)

	return analyzer.namesGlobal(name) || isAmbient(symbol.ValueDeclaration())
}

// declaredAccessor is the accessor with a visible body that TypeScript finds
// behind a member, or nil.
func (analyzer *Analyzer) declaredAccessor(node *shimast.Node, name string, kind memberKind) *shimast.Node {
	property := analyzer.checker.GetPropertyOfType(analyzer.checker.GetTypeAtLocation(node.Expression()), name)
	if property == nil {
		return nil
	}

	for _, declaration := range property.Declarations() {
		if isAccessor(declaration, kind) && analyzer.visibleBody(declaration) {
			return declaration
		}
	}

	return nil
}

// hasMember reports whether a member with a name can run a function of the
// project.
func (analyzer *Analyzer) hasMember(key memberKey) bool {
	return len(analyzer.memberIndex().under(key)) > settings.EmptyLength
}

// under are the functions that a member with a name can run: also those whose
// own name is not known. Every question about the functions behind a name is
// asked here, because the ones under the name alone are never all of them.
func (index *memberIndex) under(key memberKey) []memberFunction {
	unnamed := index.functions[memberKey{name: anyName, kind: key.kind}]
	if len(unnamed) == settings.EmptyLength || key.name == anyName {
		return index.functions[key]
	}

	return slices.Concat(index.functions[key], unnamed)
}

// isAnyCalled reports whether something holds for one of the functions that a call of a member
// with a name can run. One that was put into an object under an unknown name counts where the
// type of the receiver can be the one of that object. Each call asks, and a project can have
// many functions of which few count, so no list of them is made.
func (analyzer *Analyzer) isAnyCalled(name string, callee *shimast.Node, holds func(memberFunction) bool) bool {
	index := analyzer.memberIndex()
	receiver := analyzer.checker.GetTypeAtLocation(callee.Expression())
	holder := analyzer.knownObject(callee.Expression())

	return slices.ContainsFunc([]string{name, anyName}, func(under string) bool {
		return slices.ContainsFunc(index.functions[memberKey{name: under, kind: calledMember}],
			func(member memberFunction) bool {
				return analyzer.canHaveUnnamed(member, name, receiver) &&
					!analyzer.isInOther(member, name, holder) && holds(member)
			})
	})
}

func isAccessor(declaration *shimast.Node, kind memberKind) bool {
	return kind == getterMember && declaration.Kind == shimast.KindGetAccessor ||
		kind == setterMember && declaration.Kind == shimast.KindSetAccessor
}

// disturbanceByName is what the functions of the project that a member with a
// name can run do not leave as it is.
func (analyzer *Analyzer) disturbanceByName(key memberKey) disturbance {
	asked := joinedKey{
		member: key, resolved: nil, byName: true, elsewhere: false, ofArray: false, foreign: nil, holder: nil,
		apart: false,
	}

	return analyzer.effects.joinedOnce(asked, func() *functionEffects {
		result := noEffects(nil)

		members := analyzer.runMembers(key)
		if !key.kind.isRunByLibrary() {
			// What an object of the type of the receiver can have is asked by its name (named).
			members = slices.DeleteFunc(slices.Clone(analyzer.memberIndex().under(key)),
				func(member memberFunction) bool { return member.unnamed })
		}

		for _, member := range members {
			disturbed := analyzer.disturbanceOfMember(member, key.kind)
			result.disturbed = result.disturbed.joined(&disturbed)
		}

		return result
	}).disturbed
}

// disturbanceOfMember is what a function behind a member does not leave as it
// is.
func (analyzer *Analyzer) disturbanceOfMember(member memberFunction, kind memberKind) disturbance {
	if member.declaration == nil {
		return anyDisturbance()
	}

	effects := analyzer.effectsOf(member.declaration)

	switch {
	case !kind.isRunByLibrary():
		return effects.disturbed
	case kind.run() == generatorMember:
		return steppedDisturbance(effects)
	case kind.run() == speciesMember:
		// A constructor writes the fields of the object it makes.
		return effects.byLibrary.withoutValues()
	default:
		return effects.byLibrary
	}
}

// memberIndex are the functions of the project that a member can run.
func (analyzer *Analyzer) memberIndex() *memberIndex {
	if analyzer.effects.members != nil {
		return analyzer.effects.members
	}

	analyzer.effects.members = &memberIndex{
		functions: map[memberKey][]memberFunction{}, kinds: map[memberKind][]memberFunction{},
		subclasses: map[*shimast.Node][]*shimast.Node{}, bases: nil, importers: nil,
		declared: map[*shimast.Node]map[memberKey]*shimast.Node{}, names: nil,
		runs: map[memberKey][]memberFunction{}, inheriting: nil, holders: map[*shimast.Node]bool{},
		disguised: false, generators: nil, stepped: nil, testers: nil, runners: nil, iterators: nil,
		hidesRunners: false, moves: false, unmakesErrors: false, unmakesClasses: false,
		transfers: nil, reached: sync.OnceValue(analyzer.collectReached),
		fillsLibrary: sync.OnceValue(analyzer.fillsLibrary),
		concealed:    nil, taking: map[*shimast.Node]bool{}, concealedFor: map[concealedRun]bool{},
		concealedIn: map[*shimchecker.Type]bool{}, replacedGlobals: map[string]bool{},
		fillsGlobal:      sync.OnceValue(analyzer.fillsGlobal),
		copiesIntoGlobal: sync.OnceValue(analyzer.copiesIntoGlobal),
		owners:           map[string][]*shimast.Node{},
		complete:         false, copies: false, retargets: false, rebasings: nil, rebased: map[*shimast.Node]bool{},
		writtenInto: map[string][]memberFunction{},
		callsHidden: sync.OnceValue(analyzer.hidesFunctions),
		foreign:     sync.OnceValue(analyzer.collectForeign), behindClass: map[foreignKey][]memberFunction{},
		claimed: map[*shimast.Symbol][]*shimast.Node{},
		unseen:  map[string][]*shimchecker.Type{}, fromAny: sync.OnceValue(analyzer.collectFromAny),
		promised: nil, untyped: sync.OnceValue(analyzer.collectUntyped),
		parseReplaced: sync.OnceValue(func() bool {
			return analyzer.isParseReplaced(analyzer.memberIndex().reachesLibrary)
		}),
		retyped: nil, fitted: map[*shimchecker.Type]*fittedType{},
		underType: map[typePair]bool{}, untypedAs: map[*shimchecker.Type]bool{},
		fromLibrary: analyzer.fromLibrary,
		narrowed:    map[*shimast.Symbol]bool{}, elementNarrowed: false,
		misled: map[*shimast.Symbol]bool{}, loose: map[*shimast.Symbol]bool{},
		named: map[askedMember][]memberFunction{}, behind: map[askedMember]*namedFunctions{},
		accepted: map[askedMember][]memberFunction{}, exports: map[string][]*shimast.Node{},
		replaced: map[string]bool{}, errorClasses: nil, givesErrors: false,
		crossed: map[crossing]bool{}, typedCalls: nil, bringsFunctions: false,
		thisUsers: nil, namesThis: map[*shimast.Node]bool{}, taken: map[takenMember]bool{},
		detached: map[*shimast.Node]bool{}, copied: sync.OnceValue(analyzer.collectCopiedGetters),
		brought:  map[string][]*shimchecker.Type{},
		searched: map[*shimchecker.Type]bool{}, readsBrought: map[*shimchecker.Type]bool{},
		searchedForFunctions: map[*shimchecker.Type]bool{},
		sends:                false, bringsAll: false, bringsUnknown: false,
	}

	for _, file := range analyzer.program.SourceFiles() {
		if analyzer.isProjectFile(file) {
			analyzer.collectMembers(file.AsNode())
		}
	}

	analyzer.resolveAssertedParameters()
	analyzer.collectConcealed()
	analyzer.givenErrors()
	analyzer.collectTypedCalls()

	analyzer.effects.members.complete = true
	analyzer.collectRebased()

	return analyzer.effects.members
}

func (analyzer *Analyzer) collectInstanceTest(test *shimast.BinaryExpression) {
	if test.OperatorToken.Kind == shimast.KindInstanceOfKeyword && !analyzer.hasOnlyOwnObjects(test.Right) {
		analyzer.collectNarrowed(test.Left)
		analyzer.collectMisled(test.Left, false)
	}
}

func (analyzer *Analyzer) collectMembers(node *shimast.Node) {
	analyzer.collectDeclaredMember(node)
	analyzer.collectLoose(node)
	analyzer.collectCrossing(node)
	analyzer.collectUse(node)
	node.ForEachChild(func(child *shimast.Node) bool {
		analyzer.collectMembers(child)

		return false
	})
}

// collectUse adds what a node other than the declaration of a member shows.
func (analyzer *Analyzer) collectUse(node *shimast.Node) {
	switch {
	case shimast.IsFunctionLike(node):
		if index := analyzer.effects.members; node.Body() != nil && isGenerator(node) {
			index.generators = append(index.generators, node)
		}
	case isClass(node):
		analyzer.collectSubclass(node)
		analyzer.collectInheriting(node)
	case exportsImport(node):
		analyzer.effects.members.importers = append(analyzer.effects.members.importers, node)
	case assertedType(node) != nil:
		analyzer.collectDisguise(node)
	default:
		analyzer.collectExpression(node)
	}
}

func (analyzer *Analyzer) collectExpression(node *shimast.Node) {
	switch node.Kind {
	case shimast.KindCallExpression, shimast.KindNewExpression:
		writer := analyzer.objectWriter(node)
		analyzer.collectLibraryWrite(node, writer)
		analyzer.collectMove(node, writer)
		analyzer.collectGuard(node)

		if analyzer.declaredInStandardLibrary(node) {
			analyzer.collectHiddenRunner(node)
		}
	case shimast.KindIdentifier:
		analyzer.collectWriterUse(node)
	case shimast.KindThisKeyword:
		analyzer.collectThisUser(node)
	case shimast.KindObjectBindingPattern, shimast.KindObjectLiteralExpression:
		analyzer.collectTakenByPattern(node)
	case shimast.KindPropertyAccessExpression, shimast.KindElementAccessExpression:
		analyzer.collectTakenMember(node)
		analyzer.collectWrittenMember(node)

		if node.Kind == shimast.KindElementAccessExpression {
			analyzer.collectWriterUse(node)
		}
	case shimast.KindBinaryExpression:
		analyzer.collectInstanceTest(node.AsBinaryExpression())
	default:
	}
}

// add adds a function that code of the project, or code outside it, puts in
// the place of a member.
func (index *memberIndex) add(name string, kind memberKind, member memberFunction) {
	if !member.given {
		index.writtenInto[name] = append(index.writtenInto[name], member)
	}

	index.declareFunction(name, kind, member)
}

// declareFunction adds a function that a member has from the start.
func (index *memberIndex) declareFunction(name string, kind memberKind, member memberFunction) {
	key := memberKey{name: name, kind: kind}
	if len(index.functions[key]) == settings.EmptyLength && !slices.Contains(index.names, name) {
		index.names = append(index.names, name)
	}

	if functions := index.functions[key]; member.declaration != nil || !slices.Contains(functions, member) {
		index.functions[key] = append(functions, member)
		index.kinds[kind] = append(index.kinds[kind], member)
	}
}

// collectSubclass adds a class to the subclasses of every class it extends.
// A class that extends the result of a call (a mixin) is found through the
// types of its instances. The search needs no limit: it goes on from the declared
// type of each class (baseTypes), so it meets every class once, and no type that
// is longer at every step.
func (analyzer *Analyzer) collectSubclass(class *shimast.Node) {
	if class.Symbol() == nil {
		return
	}

	index := analyzer.effects.members

	declared := shimchecker.Checker_getDeclaredTypeOfSymbol(analyzer.checker, class.Symbol())
	if analyzer.isError(declared) {
		index.errorClasses = append(index.errorClasses, declared)
	}

	open := []*shimchecker.Type{declared}
	seen := map[*shimchecker.Type]bool{}

	for len(open) > settings.EmptyLength {
		current := open[settings.FirstElement]
		open = open[singleArgument:]

		if current == nil || seen[current] {
			continue
		}

		seen[current] = true
		index.extends(class, analyzer.classOf(current))
		open = append(open, analyzer.baseTypes(current)...)
	}
}

// extends records that a class extends another one, or nil.
func (index *memberIndex) extends(class, base *shimast.Node) {
	if base != nil && base != class {
		if len(index.subclasses[base]) == settings.EmptyLength {
			index.bases = append(index.bases, base)
		}

		index.subclasses[base] = append(index.subclasses[base], class)
	}
}

// classOf is the class a type is the instance type of, or nil.
func (*Analyzer) classOf(current *shimchecker.Type) *shimast.Node {
	if current.Symbol() == nil || current.Symbol().ValueDeclaration() == nil ||
		!isClass(current.Symbol().ValueDeclaration()) {
		return nil
	}

	return current.Symbol().ValueDeclaration()
}

// baseTypes are the members of a union or an intersection, or the types the
// class of a type extends.
func (analyzer *Analyzer) baseTypes(current *shimchecker.Type) []*shimchecker.Type {
	if current.Flags()&shimchecker.TypeFlagsUnionOrIntersection != noFlags {
		return current.Types()
	}

	if analyzer.classOf(current) == nil {
		return nil
	}

	return shimchecker.Checker_getBaseTypes(
		analyzer.checker, shimchecker.Checker_getDeclaredTypeOfSymbol(analyzer.checker, current.Symbol()))
}

// addToEveryName adds a function under every name of a type, because the name
// it is written under is not known, and under any name when the type shows no
// member that can be called.
func (analyzer *Analyzer) addToEveryName(current *shimchecker.Type, member memberFunction) {
	names := analyzer.calledNames(current)
	for _, name := range names {
		analyzer.effects.members.add(name, calledMember, member)
	}

	// An index signature shows no name.
	if len(names) == settings.EmptyLength ||
		len(shimchecker.Checker_getIndexInfosOfType(analyzer.checker, current)) > settings.EmptyLength {
		analyzer.effects.members.add(anyName, calledMember, member)
	}
}

// calledNames are the names of the members of a type that can be called.
func (analyzer *Analyzer) calledNames(current *shimchecker.Type) []string {
	var names []string

	if current == nil {
		return names
	}

	for _, property := range shimchecker.Checker_getPropertiesOfType(analyzer.checker, current) {
		if analyzer.canTypeBeCalled(shimchecker.Checker_getTypeOfSymbol(analyzer.checker, property)) {
			names = append(names, property.Name())
		}
	}

	return names
}

// writtenValue is the value an assignment writes into a target, or nil when it
// is a part of a value; false when the target is not written.
func writtenValue(target *shimast.Node) (*shimast.Node, bool) {
	placed := outerParent(target)

	for placed.parent != nil && skipOuter(placed.parent) == target {
		placed = outerParent(placed.parent)
	}

	if placed.parent == nil {
		return nil, false
	}

	if placed.parent.Kind == shimast.KindBinaryExpression {
		expression := placed.parent.AsBinaryExpression()
		if expression.Left == placed.child && isAssignmentOperator(expression.OperatorToken.Kind) &&
			!inAssignmentPattern(placed.parent) {
			return expression.Right, true
		}
	}

	return nil, inAssignmentPattern(placed.child)
}

// inAssignmentPattern reports whether an expression is a target inside the
// pattern of an assignment or of a loop: [target] = value, ({ name: target } =
// value), for (target of values).
func inAssignmentPattern(node *shimast.Node) bool {
	child := node
	if isAssignedTarget(child) {
		// target = value inside a pattern gives the target a default value.
		child = child.Parent
	}

	for child.Parent != nil && isPatternPart(child, child.Parent) {
		child = child.Parent
	}

	return isAssignedPattern(child) || isLoopTarget(child)
}

// isAssignedTarget reports whether a node is on the left of =.
func isAssignedTarget(node *shimast.Node) bool {
	if node.Parent == nil || node.Parent.Kind != shimast.KindBinaryExpression {
		return false
	}

	expression := node.Parent.AsBinaryExpression()

	return expression.Left == node && expression.OperatorToken.Kind == shimast.KindEqualsToken
}

func isAssignedPattern(node *shimast.Node) bool {
	return (node.Kind == shimast.KindArrayLiteralExpression || node.Kind == shimast.KindObjectLiteralExpression ||
		node.Kind == shimast.KindParenthesizedExpression) && isAssignedTarget(node)
}

// isLoopTarget reports whether a node is what a loop assigns its values to.
func isLoopTarget(node *shimast.Node) bool {
	return node.Parent != nil &&
		(node.Parent.Kind == shimast.KindForOfStatement || node.Parent.Kind == shimast.KindForInStatement) &&
		node.Parent.AsForInOrOfStatement().Initializer == node
}

// isPatternPart reports whether a node can be a part of a pattern together
// with its parent: an element, the target of a property, the target of a
// default value.
func isPatternPart(child, parent *shimast.Node) bool {
	switch parent.Kind {
	case shimast.KindPropertyAssignment:
		return parent.Initializer() == child
	case shimast.KindShorthandPropertyAssignment:
		return parent.Name() == child
	case shimast.KindArrayLiteralExpression, shimast.KindObjectLiteralExpression, shimast.KindSpreadElement,
		shimast.KindSpreadAssignment, shimast.KindParenthesizedExpression:
		return true
	default:
		return false
	}
}

// collectDeclaredMember adds the function a member of a class or an object
// literal runs. The value of a field is taken only when it is written there or
// names a function: another value that can be called has no declaration.
func (analyzer *Analyzer) collectDeclaredMember(node *shimast.Node) {
	name, _ := analyzer.nameWrittenIn(node)

	declaration, runs := analyzer.declaredFunction(node)
	if !runs {
		return
	}

	analyzer.whenRun(writtenInitializer(node), name, func() { analyzer.addDeclaration(node, declaration, name) })
}

// addDeclaration adds the function that a member is declared with, under its name or
// under anyName.
func (analyzer *Analyzer) addDeclaration(node, declaration *shimast.Node, name string) {
	kind := calledMember
	if shimast.IsFunctionLike(node) {
		kind = kindOfMember(node)
	}

	analyzer.addDeclared(node, memberKey{name: name, kind: kind}, analyzer.declaredMember(node, declaration, name))

	if isClass(node.Parent) && name != anyName && declaration != nil && !isStatic(node) {
		analyzer.effects.members.declare(node.Parent, memberKey{name: name, kind: kind}, declaration)
	}
}

// declaredMember is the function that a member is declared with. A value whose type cannot be
// called, under a key whose name is not known, counts only for the object that its literal
// makes: { [goods.id]: goods }.
func (analyzer *Analyzer) declaredMember(node, declaration *shimast.Node, name string) memberFunction {
	member := projectMember(declaration)
	member.uncallable = analyzer.isUncallable(node)
	member.inherits = isClass(node.Parent) && analyzer.leavesProject(node.Parent)

	if declaration == nil {
		member.owner = node.Parent
	}

	if name == anyName && member.uncallable && node.Name().Kind == shimast.KindComputedPropertyName {
		return analyzer.writtenInto(node.Parent, name, node.Name().Expression()).called(member)
	}

	return member
}

// writtenInitializer is the value that a field or a property is written with, or nil for
// every other member.
func writtenInitializer(member *shimast.Node) *shimast.Node {
	if member.Kind != shimast.KindPropertyDeclaration && member.Kind != shimast.KindPropertyAssignment {
		return nil
	}

	return member.Initializer()
}

// addDeclared adds a member, and what a call of it runs when it is a getter
// that gives a function.
func (analyzer *Analyzer) addDeclared(node *shimast.Node, key memberKey, member memberFunction) {
	analyzer.effects.members.declareFunction(key.name, key.kind, member)

	if key.kind == getterMember && analyzer.givesFunction(node) {
		given := unknownMember()
		given.owner = node.Parent
		analyzer.effects.members.declareFunction(key.name, calledMember, given)
	}
}

// isUncallable reports whether a field gets a value whose type cannot be
// called.
func (analyzer *Analyzer) isUncallable(member *shimast.Node) bool {
	switch member.Kind {
	case shimast.KindPropertyDeclaration, shimast.KindPropertyAssignment:
		return !analyzer.holdsFunction(member.Initializer())
	case shimast.KindShorthandPropertyAssignment, shimast.KindParameter:
		return !analyzer.holdsFunction(member.Name())
	default:
		return false
	}
}

// declaredFunction is the function a member declaration gives its member, nil
// for one that is not known, and false when the member runs none.
func (analyzer *Analyzer) declaredFunction(node *shimast.Node) (*shimast.Node, bool) {
	switch node.Kind {
	case shimast.KindMethodDeclaration, shimast.KindGetAccessor, shimast.KindSetAccessor:
		return node, node.Body() != nil
	case shimast.KindPropertyDeclaration, shimast.KindPropertyAssignment:
		if node.Initializer() == nil {
			return nil, false
		}

		return analyzer.functionValue(node.Initializer()), true
	case shimast.KindShorthandPropertyAssignment:
		return analyzer.functionOfSymbol(analyzer.checker.GetShorthandAssignmentValueSymbol(node)), true
	case shimast.KindParameter:
		// constructor(readonly run: () => void) declares a field, and the caller
		// writes it.
		return nil, isParameterProperty(node)
	default:
		return nil, false
	}
}

// holdsFunction reports whether the type of a value, or of what an assertion
// hides, can be called.
func (analyzer *Analyzer) holdsFunction(value *shimast.Node) bool {
	return analyzer.canTypeBeCalled(analyzer.checker.GetTypeAtLocation(value)) ||
		analyzer.canTypeBeCalled(analyzer.checker.GetTypeAtLocation(skipOuter(value)))
}

// givesFunction reports whether a function can return one: what a getter gives
// runs when the member is called.
func (analyzer *Analyzer) givesFunction(function *shimast.Node) bool {
	signature := analyzer.checker.GetSignatureFromDeclaration(function)

	return signature == nil ||
		analyzer.canTypeBeCalled(shimchecker.Checker_getReturnTypeOfSignature(analyzer.checker, signature))
}

// isPlacedIn reports whether an object that gets a member can be one the
// standard library made.
func (analyzer *Analyzer) isPlacedIn(object *shimast.Node) bool {
	current := analyzer.checker.GetTypeAtLocation(object)

	return current == nil || current.Flags()&shimchecker.TypeFlagsObject == noFlags ||
		analyzer.isLibraryObject(current) || inStandardLibrary(current.Symbol()) && !analyzer.isDictionary(current)
}

// isPosition reports whether a member is accessed by a number: an element of
// an array is a value the library hands on, and never runs.
func (analyzer *Analyzer) isPosition(target *shimast.Node) bool {
	if target.Kind != shimast.KindElementAccessExpression || !analyzer.isArrayLikeNode(target.Expression()) {
		return false
	}

	return analyzer.isNumberKey(target)
}

// isNumberKey reports whether a member is accessed by a number, which names no method.
func (analyzer *Analyzer) isNumberKey(access *shimast.Node) bool {
	if access.Kind != shimast.KindElementAccessExpression {
		return false
	}

	key := analyzer.checker.GetTypeAtLocation(access.AsElementAccessExpression().ArgumentExpression)

	return key != nil && key.Flags()&shimchecker.TypeFlagsNumberLike != noFlags
}

func kindOfMember(declaration *shimast.Node) memberKind {
	switch declaration.Kind {
	case shimast.KindGetAccessor:
		return getterMember
	case shimast.KindSetAccessor:
		return setterMember
	default:
		return calledMember
	}
}

func (index *memberIndex) declare(class *shimast.Node, key memberKey, declaration *shimast.Node) {
	if index.declared[class] == nil {
		index.declared[class] = map[memberKey]*shimast.Node{}
	}

	index.declared[class][key] = declaration
}

// canTypeBeCalled reports whether a value of a type can be a function or a
// class: a type that hides what it is (any, unknown, a type parameter) can be.
func (analyzer *Analyzer) canTypeBeCalled(current *shimchecker.Type) bool {
	if current == nil {
		return true
	}

	if current.Flags()&shimchecker.TypeFlagsUnionOrIntersection != noFlags {
		return slices.ContainsFunc(current.Types(), analyzer.canTypeBeCalled)
	}

	return current.Flags()&referenceFlags != noFlags &&
		(current.Flags()&shimchecker.TypeFlagsObject == noFlags || analyzer.isCallableType(current) ||
			len(shimchecker.Checker_getSignaturesOfType(
				analyzer.checker, current, shimchecker.SignatureKindConstruct)) > settings.EmptyLength ||
			len(shimchecker.Checker_getPropertiesOfType(analyzer.checker, current)) == settings.EmptyLength)
}

// nameWrittenIn is the name a member of a class or an object literal is
// written with, or anyName for another node and for a name that is not known.
func (analyzer *Analyzer) nameWrittenIn(member *shimast.Node) (string, bool) {
	if member.Parent == nil || member.Name() == nil || !isParameterProperty(member) &&
		!isClass(member.Parent) && member.Parent.Kind != shimast.KindObjectLiteralExpression {
		return anyName, false
	}

	return analyzer.nameWritten(member.Name())
}

// nameWritten is the name a member is declared or accessed under, or false
// when it is not known: a computed name is known when its type is one text, one
// number or one symbol.
func (analyzer *Analyzer) nameWritten(name *shimast.Node) (string, bool) {
	switch name.Kind {
	case shimast.KindIdentifier, shimast.KindPrivateIdentifier, shimast.KindStringLiteral,
		shimast.KindNumericLiteral, shimast.KindNoSubstitutionTemplateLiteral:
		return nameText(name), true
	case shimast.KindComputedPropertyName:
		return analyzer.nameOfKey(name.Expression())
	default:
		return anyName, false
	}
}

// nameOfKey is the name an expression in brackets stands for. The type of an
// expression is no proof of it, because an assertion gives any type: only a
// text written in place, a constant that is one, and a symbol are known.
func (analyzer *Analyzer) nameOfKey(key *shimast.Node) (string, bool) {
	key = skipOuter(key)

	switch key.Kind {
	case shimast.KindStringLiteral, shimast.KindNumericLiteral, shimast.KindNoSubstitutionTemplateLiteral:
		return nameText(key), true
	case shimast.KindIdentifier:
		if symbol := analyzer.valueSymbol(key); symbol != nil && isConstant(symbol) &&
			symbol.ValueDeclaration().Initializer() != nil && isTextLiteral(symbol.ValueDeclaration().Initializer()) {
			return nameText(skipOuter(symbol.ValueDeclaration().Initializer())), true
		}
	case shimast.KindPropertyAccessExpression:
		if symbol := analyzer.standardSymbol(key); symbol != "" {
			return symbol, true
		}
	default:
	}

	return anyName, false
}

func isTextLiteral(node *shimast.Node) bool {
	switch skipOuter(node).Kind {
	case shimast.KindStringLiteral, shimast.KindNumericLiteral, shimast.KindNoSubstitutionTemplateLiteral:
		return true
	default:
		return false
	}
}

// standardSymbol is the name of a member whose key is a symbol of the standard
// library, such as Symbol.iterator, or "" for another expression. The name
// comes from the declaration of the library, which no assertion changes.
func (analyzer *Analyzer) standardSymbol(key *shimast.Node) string {
	symbol := analyzer.checker.GetSymbolAtLocation(key.Name())
	if symbol == nil || symbol.ValueDeclaration() == nil || symbol.ValueDeclaration().Parent == nil ||
		analyzer.isProjectFile(sourceFileOf(symbol.ValueDeclaration())) ||
		symbol.ValueDeclaration().Parent.Name() == nil ||
		symbol.ValueDeclaration().Parent.Name().Text() != symbolConstructorName {
		return ""
	}

	// No name of a member starts with the sign.
	return symbolNameSign + symbol.Name()
}

// symbolNameSign starts the name of a member whose key is a symbol.
const symbolNameSign = "@@"

// accessedName is the name of the member a property or element access reads,
// or false when it is not known.
func (analyzer *Analyzer) accessedName(node *shimast.Node) (string, bool) {
	if node.Kind == shimast.KindPropertyAccessExpression {
		return node.Name().Text(), true
	}

	return analyzer.nameOfKey(node.AsElementAccessExpression().ArgumentExpression)
}

// isLiteralValue reports whether an expression is written as a value that
// cannot be called.
func isLiteralValue(node *shimast.Node) bool {
	switch skipOuter(node).Kind {
	case shimast.KindNumericLiteral, shimast.KindStringLiteral, shimast.KindNoSubstitutionTemplateLiteral,
		shimast.KindTemplateExpression, shimast.KindTrueKeyword, shimast.KindFalseKeyword, shimast.KindNullKeyword,
		shimast.KindArrayLiteralExpression, shimast.KindObjectLiteralExpression:
		return true
	default:
		return false
	}
}

func isStatic(node *shimast.Node) bool {
	return node.ModifierFlags()&shimast.ModifierFlagsStatic != noFlags
}

// nameOfMember is the name of a member, or "" for a computed one.
func nameOfMember(node *shimast.Node) string {
	name := node.Name()
	if name == nil {
		return ""
	}

	switch name.Kind {
	case shimast.KindIdentifier, shimast.KindPrivateIdentifier:
		return name.Text()
	case shimast.KindStringLiteral, shimast.KindNumericLiteral, shimast.KindNoSubstitutionTemplateLiteral:
		return nameText(name)
	default:
		return ""
	}
}

// functionValue is the function an expression stands for: one written there,
// or one it names; nil for any other value.
func (analyzer *Analyzer) functionValue(node *shimast.Node) *shimast.Node {
	node = skipOuter(node)

	switch node.Kind {
	case shimast.KindArrowFunction, shimast.KindFunctionExpression:
		return node
	case shimast.KindIdentifier:
		return analyzer.functionOfSymbol(analyzer.checker.GetSymbolAtLocation(node))
	default:
		return nil
	}
}

// functionOfSymbol is the function a name always stands for: a function
// declaration, or a constant that a function is written into.
func (analyzer *Analyzer) functionOfSymbol(symbol *shimast.Symbol) *shimast.Node {
	symbol = analyzer.withoutAlias(symbol)
	if symbol == nil || symbol.ValueDeclaration() == nil || analyzer.isRewritten(symbol) {
		return nil
	}

	switch symbol.ValueDeclaration().Kind {
	case shimast.KindFunctionDeclaration:
		return analyzer.implementationOf(symbol)
	case shimast.KindVariableDeclaration:
		return analyzer.functionInConstant(symbol.ValueDeclaration())
	case shimast.KindFunctionExpression:
		// Inside of a function expression its own name cannot be assigned
		// (https://tc39.es/ecma262/#sec-runtime-semantics-instantiateordinaryfunctionexpression).
		return symbol.ValueDeclaration()
	default:
		return nil
	}
}

// implementationOf is the declaration of a function that has the body: it
// comes after its overloads.
func (analyzer *Analyzer) implementationOf(symbol *shimast.Symbol) *shimast.Node {
	for _, implementation := range symbol.Declarations() {
		if implementation.Kind == shimast.KindFunctionDeclaration && analyzer.visibleBody(implementation) {
			return implementation
		}
	}

	return nil
}

// functionInConstant is the function written into a constant of the project,
// or nil.
func (analyzer *Analyzer) functionInConstant(declaration *shimast.Node) *shimast.Node {
	if !isConstantDeclaration(declaration) || declaration.Initializer() == nil ||
		!analyzer.isProjectFile(sourceFileOf(declaration)) {
		return nil
	}

	function := skipOuter(declaration.Initializer())
	if function.Kind == shimast.KindArrowFunction || function.Kind == shimast.KindFunctionExpression {
		return function
	}

	return nil
}
