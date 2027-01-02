package analyze

import (
	"slices"
	"strconv"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// obligation is one goal z3 must prove: a value stored in a place whose
// declared type has a condition (a return value, an argument, a variable, a
// field, an element). term is the value the counterexample shows.
type obligation struct {
	node *shimast.Node
	goal smt.Term
	term smt.Term
	// absent is when the value is undefined, shown as undefined in a
	// counterexample; it is nil when the value is never undefined.
	absent    *smt.Term
	condition string
	what      string
	shows     string
	// stored says what place the whole value is stored in, and part which part of it this is.
	stored string
	part   string
	path   []smt.Term
	// hidden marks an obligation whose term is not a value of the program.
	hidden bool
	// observed is the number of values that were observed before.
	observed int
}

// obligationTarget names the place a value is stored in, for messages: what
// describes the obligation and shows labels the value in a counterexample,
// both for the path of a part of the value (.price, [0], [].sku).
type obligationTarget struct {
	what  func(path string) string
	shows func(path string) string
}

// target is an obligationTarget whose texts are prefix, the path and suffix.
func target(whatPrefix, whatSuffix, showsPrefix, showsSuffix string) obligationTarget {
	return obligationTarget{
		what:  func(path string) string { return whatPrefix + path + whatSuffix },
		shows: func(path string) string { return showsPrefix + path + showsSuffix },
	}
}

// place is where a value is stored: the node reported, the target, the path
// of the part of the value, and the conditions under which the part exists.
type place struct {
	node      *shimast.Node
	target    obligationTarget
	path      string
	condition []smt.Term
	optional  bool
	// written is set where a value the prover does not know needs no obligation
	// when its written type keeps the condition: in a list or under a key.
	written bool
}

// at is the place of a part of the value.
func (current place) at(path string, condition []smt.Term, optional bool) place {
	return place{
		node:      current.node,
		target:    current.target,
		path:      current.path + path,
		condition: slices.Concat(current.condition, condition),
		optional:  optional,
		written:   current.written,
	}
}

// hasConditions reports whether a value of the shape can break a condition
// TypeScript does not guarantee: a library contract somewhere in it, or a
// part the plugin cannot check.
func (analyzer *Analyzer) hasConditions(declared *shape) bool {
	if known, found := analyzer.conditions[declared]; found {
		return known
	}

	seen := map[*shape]bool{}
	found := findPart(declared, func(part *shape) bool {
		return analyzer.conditions[part] || hasCondition(part)
	}, seen) != nil

	if !found && len(analyzer.incomplete) > settings.EmptyLength {
		// A part that is not filled yet can still get a condition.
		return false
	}

	analyzer.conditions[declared] = found

	if !found {
		// Nothing in the shape has a condition, so none of its parts has one.
		for part := range seen {
			analyzer.conditions[part] = false
		}
	}

	return found
}

// hasCondition reports whether a shape itself, without its parts, can be
// broken by a value TypeScript allows.
func hasCondition(declared *shape) bool {
	return declared.kind == shapeUnsupported ||
		declared.kind == shapeScalar && declared.contract.Predicate != nil
}

// isAnalysed reports whether the prover can prove every condition inside a
// shape for a value of that shape. A condition in a part it does not analyse,
// such as a union or a tuple, is always CP200, also for a value that was checked.
func (analyzer *Analyzer) isAnalysed(declared *shape) bool {
	if known, found := analyzer.analysed[declared]; found {
		return known
	}

	known := findPart(declared, func(part *shape) bool {
		inner, _ := optionalInner(part)

		return inner.kind != shapeScalar && inner.kind != shapeObject && inner.kind != shapeArray &&
			analyzer.hasConditions(inner)
	}, map[*shape]bool{}) == nil
	analyzer.analysed[declared] = known

	return known
}

// obligateShape records that a value stored in a place satisfies the shape
// declared there: every field of an object, every element of an array and
// every number, string or boolean with a library contract.
func (prover *prover) obligateShape(declared *shape, stored value, where place) {
	if prover.obligateFunctions(declared, where) {
		// The message about its functions says already that nothing shows the type of the value.
		stored.term.Mark &^= uncheckedMark
	}

	prover.obligateContents(declared, stored, where)
}

// obligateContents is obligateShape without the functions in the value.
func (prover *prover) obligateContents(declared *shape, stored value, where place) {
	prover.exposeTo(declared, stored)
	prover.obligateSetters(declared, stored, where)

	if !where.written || stored.source == nil || !prover.keepsWritten(declared, stored.source, stored) {
		prover.obligateParts(declared, stored, where)
	}
}

func (prover *prover) obligateParts(declared *shape, stored value, where place) {
	if isWrittenNull(stored) && slices.ContainsFunc(flattened(declared), isNullShape) {
		return
	}

	inner, union := optionalInner(declared)
	stored = prover.claimedThere(expressionGiven(stored, where), stored)
	stored, where = prover.defined(declared, inner, stored,
		where.at("", nil, union || where.optional || prover.acceptsMissing(inner, stored, where)))
	inner = prover.functionMember(inner, stored, where)

	if !prover.analyzer.hasConditions(inner) &&
		(inner.kind != shapeScalar || !stored.mayBeAbsent() || stored.isUnchecked()) {
		prover.obligateUnderKeys(inner, stored, where)
		prover.obligatePlain(inner, stored, where)

		return
	}

	if prover.obligateBySource(inner, stored, where) {
		return
	}

	prover.obligateKnown(prover.analyzer.provenMember(inner, stored), stored, where)
}

// obligateKnown is obligateParts for a type that has a condition, and a value that is there. A
// value of an intersection is one of every member.
func (prover *prover) obligateKnown(inner *shape, stored value, where place) {
	switch inner.kind {
	case shapeScalar:
		prover.obligateScalar(inner, stored, where)
	case shapeObject:
		prover.obligateObject(inner, stored, where)
	case shapeArray:
		prover.obligateArray(inner, stored, where)
	case shapeIntersection:
		for _, member := range inner.members {
			prover.obligateParts(member, stored, where)
		}
	default:
		prover.obligateUnknown(inner, where, where.target.what(where.path)+" ("+whyUnknown(inner)+")")
	}
}

func whyUnknown(declared *shape) string {
	if declared.unfollowed {
		return "the prover does not know " + declared.name + "; write the type of the variable that holds the object"
	}

	return "a " + declared.name + " value the prover does not analyse"
}

// isWrittenNull reports whether a value is the literal null.
func isWrittenNull(stored value) bool {
	return !stored.isKnown() && stored.source != nil && skipOuter(stored.source).Kind == shimast.KindNullKeyword
}

func isNullShape(current *shape) bool { return isNullish(current) && current.literal != undefinedText }

// provenMember leaves the members out of a union that a known value is none of, so another
// one has to hold for it: no number, string, boolean, object or array is a function (the
// initial state S | (() => S) of a React hook) or null, and no object is a number.
func (analyzer *Analyzer) provenMember(declared *shape, stored value) *shape {
	if !stored.isKnown() || declared.kind != shapeUnion {
		return declared
	}

	possible := slices.DeleteFunc(flattened(declared), func(member *shape) bool {
		return isFunctionShape(member) || isNullish(member) || !stored.isScalar() && member.kind == shapeScalar
	})
	if len(possible) == settings.EmptyLength {
		return declared
	}

	return analyzer.unionOf(possible)
}

func isFunctionShape(current *shape) bool { return current.kind == shapeFunction }

// obligateUnderKeys records that a value is not known to keep the conditions
// under the keys of its type. The values under a key are not proven, but a value
// that code can have changed through a type without these conditions cannot be
// taken as one that has them.
func (prover *prover) obligateUnderKeys(declared *shape, stored value, where place) {
	if prover.analyzer.asksUnderKeys(declared) && prover.changedUnderKeys(declared, stored, map[visitedValue]bool{}) {
		prover.obligateUnknown(declared, where, where.target.what(where.path)+
			" (it can have been changed through a type without its conditions)")
	}
}

// changedUnderKeys reports whether code can have changed a value, or one that a
// literal holds, through a type without the conditions of the declared type. seen
// are the values that were asked for already: a literal can name one twice.
func (prover *prover) changedUnderKeys(declared *shape, stored value, seen map[visitedValue]bool) bool {
	changed := identityOf(stored)
	if changed == nil {
		return prover.sourceChanged(declared, stored.source)
	}

	if !firstVisit(seen, stored) {
		return false
	}

	guaranteed := changed.contractAt(prover.epoch)
	if changed.stale(prover.epoch) || guaranteed != nil && prover.analyzer.losesUnderKeys(guaranteed, declared) {
		return true
	}

	return slices.ContainsFunc(partsOfValue(stored), func(part value) bool {
		return prover.changedUnderKeys(declared, part, seen)
	})
}

// sourceChanged is changedUnderKeys for a value the prover does not analyse. It
// does not know who else holds the value, so every call can have changed it.
func (prover *prover) sourceChanged(declared *shape, source *shimast.Node) bool {
	if source == nil {
		return prover.disturbed
	}

	return prover.disturbed && !prover.analyzer.isFreshFromLibrary(skipOuter(source)) ||
		prover.sourceExposed(declared, source)
}

// sourceExposed reports whether a value of the same group was stored in a place
// whose type allows a write that breaks a condition of the declared one.
func (prover *prover) sourceExposed(declared *shape, source *shimast.Node) bool {
	groups := prover.valueGroups()

	group := groups.groupOf(source)
	if group == nil {
		return false
	}

	return slices.ContainsFunc(prover.exposedSources, func(exposed exposedSource) bool {
		if exposed.source == source || asksTheSame(exposed.declared, declared) ||
			prover.analyzer.areSeparate(exposed.source, source) || prover.analyzer.collects(source, exposed.source) ||
			!prover.analyzer.breaksInside(exposed.declared, declared) {
			return false
		}

		other := groups.groupOf(exposed.source)

		return other != nil && other.root() == group.root()
	})
}

// asksTheSame reports whether a type is another one, or that one with null or undefined beside
// it: what is written through it keeps the conditions of the other.
func asksTheSame(held, declared *shape) bool {
	return held == declared || held != nil && held.kind == shapeUnion &&
		all(held.members, func(member *shape) bool { return member == declared || isNullish(member) })
}

// collects reports whether an expression makes a new Map or Set of a value: reading what it is
// made of writes nothing.
func (analyzer *Analyzer) collects(made, given *shimast.Node) bool {
	made = skipOuter(made)
	if made.Kind != shimast.KindNewExpression || !inside(given, made) {
		return false
	}

	class := skipOuter(made.Expression())

	return class.Kind == shimast.KindIdentifier && (class.Text() == mapTypeName || class.Text() == setTypeName) &&
		analyzer.callsStandardLibrary(made)
}

// areSeparate reports whether two expressions make a new object each, and neither gets an object
// that the other can hold too: a write into one of them changes nothing in the other.
func (analyzer *Analyzer) areSeparate(first, second *shimast.Node) bool {
	return first != nil && second != nil && first != second &&
		analyzer.takesNoObject(skipOuter(first)) && analyzer.takesNoObject(skipOuter(second))
}

// takesNoObject reports whether an expression makes a new instance of a class out of nothing that
// can be an object.
func (analyzer *Analyzer) takesNoObject(made *shimast.Node) bool {
	return made.Kind == shimast.KindNewExpression && !slices.ContainsFunc(made.Arguments(), analyzer.isReference)
}

// showsNothing reports whether a declared type asks for nothing the prover
// keeps: a value of it is not known.
func (analyzer *Analyzer) showsNothing(declared *shape) bool {
	return declared.kind == shapeAnything && !analyzer.asksUnderKeys(declared)
}

// asksUnderKeys reports whether a value of a type holds values under keys, of a
// Record or an index signature, whose type has a condition.
func (analyzer *Analyzer) asksUnderKeys(declared *shape) bool {
	found, known := analyzer.underKeys[declared]
	if !known {
		found = analyzer.findUnderKeys(declared, map[*shape]bool{})
		analyzer.underKeys[declared] = found
	}

	return found
}

// losesUnderKeys reports whether a reference of type held allows a write that
// breaks a condition under a key of a value of type relied.
func (analyzer *Analyzer) losesUnderKeys(held, relied *shape) bool {
	return analyzer.asksUnderKeys(relied) && !analyzer.keepsConditions(held, relied)
}

func (analyzer *Analyzer) findUnderKeys(declared *shape, seen map[*shape]bool) bool {
	return findPart(declared, func(part *shape) bool {
		return part.indexed != nil &&
			(analyzer.hasConditions(part.indexed) || analyzer.findUnderKeys(part.indexed, seen))
	}, seen) != nil
}

// acceptsUndefined reports whether undefined is a value of a shape: a shape
// that asks for no check (unknown, any, a type declared outside the
// project), the literal undefined (also void), or a union with such a
// member.
func acceptsUndefined(declared *shape) bool {
	switch declared.kind {
	case shapeAnything, shapeNever:
		return true
	case shapeLiteral:
		return declared.literal == undefinedText
	case shapeUnion:
		return slices.ContainsFunc(declared.members, acceptsUndefined)
	default:
		return false
	}
}

// acceptsMissing is acceptsUndefined for the place of a value. Where the type of the place is not read, as
// a type parameter, TypeScript compared it with the type of the value: that one says undefined, or the
// place does not accept it.
func (prover *prover) acceptsMissing(declared *shape, stored value, where place) bool {
	if declared.kind != shapeAnything || !declared.unresolved || !stored.mayBeAbsent() {
		return acceptsUndefined(declared)
	}

	if slices.ContainsFunc(declared.either, acceptsNothing) {
		return true
	}

	given := expressionGiven(stored, where)

	return given == nil || hasPart(prover.analyzer.checker.GetTypeAtLocation(given),
		shimchecker.TypeFlagsAnyOrUnknown|shimchecker.TypeFlagsUndefined|shimchecker.TypeFlagsVoid)
}

// acceptsNothing reports whether a member of a union is undefined, or accepts it as every value.
func acceptsNothing(member *shape) bool { return !member.unresolved && acceptsUndefined(member) }

// expressionGiven is the expression that a place gets, or nil when only a part of an expression is stored there.
func expressionGiven(stored value, where place) *shimast.Node {
	switch {
	case where.path == "":
		return storedExpression(where.node)
	case stored.source == nil:
		return nil
	default:
		return outside(stored.source)
	}
}

// hasPart reports whether one of the members of a type has one of the flags.
func hasPart(shown *shimchecker.Type, flags shimchecker.TypeFlags) bool {
	return slices.ContainsFunc(typeParts(shown), func(part *shimchecker.Type) bool {
		return part.Flags()&flags != noFlags
	})
}

// defined handles a value that can be undefined: in an optional place the
// obligations of the shape apply when it is defined; elsewhere it must be
// defined (a number, string or boolean checks this with its condition).
func (prover *prover) defined(declared, inner *shape, stored value, where place) (value, place) {
	if !stored.mayBeAbsent() {
		return stored, where
	}

	isDefined := smt.Not(absentTerm(stored))

	switch {
	case where.optional:
		stored.absent = nil
	case inner.kind != shapeScalar:
		prover.record(where, isDefined, absentOnly(stored), prover.placeName(declared, stored, where))

		stored.absent = nil
	default:
		return stored, where
	}

	return stored, where.at("", []smt.Term{isDefined}, false)
}

// placeName is the type that a message names for a place: one whose structure is not read has the name of
// the type that TypeScript shows for what it gets.
func (prover *prover) placeName(declared *shape, stored value, where place) string {
	given := expressionGiven(stored, where)
	if given == nil || !declared.unresolved {
		return declared.name
	}

	return prover.analyzer.checker.TypeToString(prover.analyzer.checker.GetTypeAtLocation(given))
}

// record adds an obligation about a value.
func (prover *prover) record(where place, goal smt.Term, stored value, condition string) {
	prover.obligations = append(prover.obligations, obligation{
		node:      where.node,
		goal:      goal,
		term:      stored.term,
		absent:    stored.absent,
		hidden:    !stored.isScalar(),
		condition: condition,
		what:      where.target.what(where.path),
		shows:     where.target.shows(where.path),
		stored:    where.target.what(""),
		part:      where.path,
		path:      slices.Concat(prover.path, where.condition),
		observed:  len(prover.observe),
	})
}

// obligateScalar records the condition of a number, string or boolean. A
// value that can be undefined must not be, unless the place is optional.
func (prover *prover) obligateScalar(declared *shape, stored value, where place) {
	sort := sortOfPrimitive(declared.contract.Primitive)
	if !stored.isScalar() || stored.term.Sort != sort {
		if declared.contract.Predicate == nil && !stored.mayBeAbsent() {
			return
		}

		opaque := prover.opaqueValue(sort, where.target.what(where.path)+" (a value the prover does not analyse)")
		opaque.absent = stored.absent
		stored = opaque
	}

	goal := smt.BooleanLiteral(true)
	if declared.contract.Predicate != nil {
		goal = smt.ApplyPredicate(declared.contract.Predicate, stored.term)
	}

	if stored.mayBeAbsent() {
		goal = smt.And(smt.Not(absentTerm(stored)), goal)
	}

	prover.record(where, goal, stored, declared.contract.Label())
}

// obligateObject records the conditions of the fields of an object.
func (prover *prover) obligateObject(declared *shape, stored value, where place) {
	if stored.object == nil {
		if prover.obligateSources(declared, prover.sourcesOf(stored, where), where) {
			return
		}

		prover.obligateUnknown(declared, where, nodeText(prover.file, where.node)+
			" (an object the prover does not analyse)")

		return
	}

	if prover.addsNoObligation(declared, stored.object) {
		return
	}

	recorded := prover.obligate(declared, stored.object)
	defer recorded()

	for _, declaredField := range declared.fields {
		if prover.keepsField(declared, stored.object, declaredField) {
			continue
		}

		prover.obligateField(declaredField, stored.object, where)
	}
}

// objectOrNull is the object type of a union that has null, undefined and one object type, or nil.
func objectOrNull(declared *shape) *shape {
	if declared.kind != shapeUnion {
		return nil
	}

	others := slices.DeleteFunc(slices.Clone(declared.members), isNullish)
	if len(others) != singleMember || others[settings.FirstElement].kind != shapeObject ||
		!slices.ContainsFunc(declared.members, isNullShape) {
		return nil
	}

	return others[settings.FirstElement]
}

// obligateBySource proves a value by where it comes from: one that has its type there already
// (keepsItsType), or null or new instances for a union of null and an object type. It reports
// false for any other value.
func (prover *prover) obligateBySource(declared *shape, stored value, where place) bool {
	if stored.mayBeAbsent() {
		// The type of a name says nothing about a value that is known to be undefined: names!.
		return false
	}

	if prover.keepsItsType(declared, stored, where) {
		return true
	}

	object := objectOrNull(declared)
	if object == nil || stored.isKnown() {
		return false
	}

	sources := slices.DeleteFunc(prover.sourcesOf(stored, where), func(source valueSource) bool {
		return source.expression.Kind == shimast.KindNullKeyword
	})

	return prover.obligateSources(object, sources, where)
}

// instanceByClass is a new instance of a class as a value of its type, when the class itself
// fulfils each condition of the declared type. The type of any other field says nothing about a
// new instance, because the constructor can leave the field without a value.
func (prover *prover) instanceByClass(declared *shape, made *shimast.Node) (value, bool) {
	if made.Kind != shimast.KindNewExpression || prover.sourceExposed(declared, made) {
		return unknownValue(), false
	}

	instance := prover.instanceType(made)
	if instance == nil || slices.ContainsFunc(declared.fields, func(asked *field) bool {
		return prover.analyzer.hasConditions(asked.shape) && !prover.analyzer.isFulfilledByClass(made, asked.name)
	}) {
		return unknownValue(), false
	}

	fresh := prover.assumeFresh(instance, nodeText(prover.file, made), nil)

	return fresh, fresh.object != nil
}

// isFulfilledByClass reports whether a field of a new instance is of its type by itself: a get
// and a method prove what they return, and the initial value of a field is proven where it stands.
// It loses its condition under another name only when that value was there before the instance, or
// when the class gives the instance away.
func (analyzer *Analyzer) isFulfilledByClass(made *shimast.Node, name string) bool {
	member := analyzer.checker.GetPropertyOfType(analyzer.checker.GetTypeAtLocation(made), name)
	if member == nil || member.ValueDeclaration() == nil {
		return false
	}

	declaration := member.ValueDeclaration()
	switch declaration.Kind {
	case shimast.KindMethodDeclaration:
		return true
	case shimast.KindGetAccessor, shimast.KindSetAccessor:
		return slices.ContainsFunc(member.Declarations(), func(accessor *shimast.Node) bool {
			return accessor.Kind == shimast.KindGetAccessor
		})
	case shimast.KindPropertyDeclaration:
		return declaration.Initializer() != nil &&
			!analyzer.canLackCondition(declaration.Initializer()) &&
			!analyzer.givesInstanceAway(analyzer.classNamed(skipOuter(made.Expression())))
	default:
		return false
	}
}

// fulfilsItself reports whether a new instance of a class of the project fulfils every condition
// of its own type by itself (isFulfilledByClass).
func (analyzer *Analyzer) fulfilsItself(made *shimast.Node) bool {
	class := analyzer.classNamed(skipOuter(made.Expression()))
	if class == nil || !analyzer.projectFiles.has(sourceFileOf(class)) {
		return true
	}

	if known, found := analyzer.fulfilledClasses[class]; found {
		return known
	}

	// A class whose fields hold an instance of itself never ends to make them.
	analyzer.fulfilledClasses[class] = false
	analyzer.fulfilledClasses[class] = all(analyzer.shapeOfClass(class).fields, func(one *field) bool {
		return !analyzer.hasConditions(one.shape) || analyzer.isFulfilledByClass(made, one.name)
	})

	return analyzer.fulfilledClasses[class]
}

// givesInstanceAway reports whether a class, or one that it extends, hands the whole instance on
// while it makes it, as register(this) does in a constructor: what gets it can change a field
// under a type without its condition.
func (analyzer *Analyzer) givesInstanceAway(class *shimast.Node) bool {
	if class == nil {
		return false
	}

	if known, found := analyzer.givenInstances[class]; found {
		return known
	}

	// A class that extends itself is an error of TypeScript.
	analyzer.givenInstances[class] = false
	extended := extendedOf(class)
	analyzer.givenInstances[class] = slices.ContainsFunc(class.Members(), givesThisInMember) ||
		extended != nil && analyzer.givesInstanceAway(analyzer.classNamed(skipOuter(extended.Expression())))

	return analyzer.givenInstances[class]
}

// givesThisInMember reports whether the constructor or the initial value of a field uses this as
// a whole, and not only to name a member of it.
func givesThisInMember(member *shimast.Node) bool {
	switch {
	case member.Kind == shimast.KindConstructor && member.Body() != nil:
		return usesWholeThis(member.Body())
	case isInstanceField(member) && member.Initializer() != nil:
		return usesWholeThis(member.Initializer())
	default:
		return false
	}
}

func usesWholeThis(node *shimast.Node) bool {
	switch {
	case node.Kind == shimast.KindThisKeyword:
		return !isMemberAccess(node.Parent) || node.Parent.Expression() != node
	case node.Kind == shimast.KindFunctionDeclaration || node.Kind == shimast.KindFunctionExpression ||
		isClassLike(node):
		// this is another one there.
		return false
	default:
		return node.ForEachChild(usesWholeThis)
	}
}

// obligateField records the conditions of one field of an object.
func (prover *prover) obligateField(declaredField *field, object *objectValue, where place) {
	if !prover.analyzer.hasConditions(declaredField.shape) {
		prover.obligatePlainField(declaredField, object, where)

		return
	}

	if declaredField.shape.kind == shapeUnsupported {
		prover.obligateUnknown(declaredField.shape, where, declaredField.name+" (not a field the prover analyses)")

		return
	}

	if prover.holdsInferred(declaredField, object) {
		return
	}

	fieldValue := prover.readField(object, declaredField.name, nil)
	if object.merged != nil && !fieldValue.isKnown() {
		prover.obligateChoices(declaredField, object, where)

		return
	}

	prover.obligateShape(declaredField.shape, fieldValue, where.at("."+declaredField.name, nil, declaredField.optional))
}

// obligateChoices is obligateField for each of the objects that conditions choose from: two
// arrays, for example, have no value in common.
func (prover *prover) obligateChoices(declaredField *field, object *objectValue, where place) {
	path := prover.path

	for _, choice := range object.choices() {
		isChosen := object.when(func(other *objectValue) smt.Term { return smt.BooleanLiteral(other == choice) })
		prover.path = appendTerm(path, isChosen)
		prover.obligateField(declaredField, choice, where)
	}

	prover.path = path
}

// holdsInferred reports whether an object has a field without an annotation already with the
// type that is asked for, and that type is one whose values the prover does not analyse, such
// as Item | null. What is stored in such a field has been proven where it was stored.
func (prover *prover) holdsInferred(asked *field, object *objectValue) bool {
	if !asked.inferred || object.isLiteral || object.shape == nil || prover.analyzer.isAnalysed(asked.shape) {
		return false
	}

	held, found := object.shape.field(asked.name)

	return found && held.shape == asked.shape && (object.identity == nil || !prover.isExposed(object.identity))
}

// obligateArray records the conditions of the elements of an array: each
// listed element of an array literal, and an arbitrary element otherwise.
func (prover *prover) obligateArray(declared *shape, stored value, where place) {
	if stored.array == nil {
		prover.obligateUnknown(declared, where, nodeText(prover.file, where.node)+
			" (an array the prover does not analyse)")

		return
	}

	element := declared.element()

	snapshot := prover.snapshotOf(stored.array)
	if !snapshot.literal {
		anyElement, facts := prover.anyElement(stored.array, nil, stored.array.label+anyElementPath)
		prover.obligateShape(element, anyElement, where.at(anyElementPath, facts, false))

		return
	}

	spread := hasSpread(snapshot.parts)
	for index, part := range snapshot.parts {
		path := "[" + strconv.Itoa(index) + "]"
		if spread {
			path = anyElementPath
		}

		if part.spread == nil {
			prover.obligateShape(element, part.value, where.at(path, nil, false))

			continue
		}

		anyElement, facts := prover.copiedElement(
			part.epoch, part.spread, nil, part.spread.label+anyElementPath, smt.BooleanLiteral(true))
		prover.obligateShape(element, anyElement, where.at(path, facts, false))
	}
}

// obligateUnknown records an obligation that depends on a value the prover
// does not analyse: it is CP200, never proven and never a counterexample.
func (prover *prover) obligateUnknown(declared *shape, where place, description string) {
	unknown := prover.opaqueValue(smt.Boolean, description).term

	prover.record(where, unknown, unknownValue(), declared.name)
}

// absentOnly is a value that shows only whether it is undefined.
func absentOnly(stored value) value {
	shown := unknownValue()
	shown.absent = stored.absent

	return shown
}
