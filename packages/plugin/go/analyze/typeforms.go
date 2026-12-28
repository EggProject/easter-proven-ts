package analyze

import (
	"slices"
	"strconv"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// valueForm is what a value of a type can be.
type valueForm int

const (
	functionForm valueForm = 1 << iota
	objectForm
	// unknownForm is a type that says nothing about the value.
	unknownForm
	// anyForm is a value of the type any, which becomes every type unasked.
	anyForm
	// parameterForm is a type parameter: an object in one use and a function
	// in the next one.
	parameterForm
	// openForm is an object that can have more members than its type says.
	openForm
)

const noForm valueForm = 0

// The steps from a type to the types inside of it.
const (
	// elementStep goes to what an object of the library holds, and indexStep to
	// what an index signature gives.
	elementStep = "element"
	indexStep   = "index"
	resultStep  = "result"
	// parameterStep goes, with the number of a parameter, to its type.
	parameterStep = "parameter "
	// restStep goes to each argument that a rest parameter takes.
	restStep = "rest"
)

// typeForms are the form of a value and the types of what is inside of it, by
// the step that leads there. A type has them once, so a type that stands in many
// places, or inside of itself, is searched once, too.
type typeForms struct {
	parts map[string][]*shimchecker.Type
	// steps are the keys of parts in the order in which they were found.
	steps []string
	// types are those that have these forms.
	types []*shimchecker.Type
	own   valueForm
	// named is the form of the named members of an object. They are what an index
	// signature gives as its elements.
	named valueForm
}

func newTypeForms() *typeForms {
	return &typeForms{
		parts: map[string][]*shimchecker.Type{}, steps: nil, types: nil, own: noForm, named: noForm,
	}
}

// addPart adds a type of what is behind a step.
func (forms *typeForms) addPart(step string, held *shimchecker.Type) {
	if _, found := forms.parts[step]; !found {
		forms.steps = append(forms.steps, step)
	}

	forms.parts[step] = append(forms.parts[step], held)
}

// placeForms are the forms of one place inside of a value. A place that a type
// does not have has no types, and one below a type that says nothing says
// nothing, too.
type placeForms struct {
	forms *typeForms
	// extra is what the place can be beside the forms of its types.
	extra valueForm
}

func (place placeForms) form() valueForm {
	if place.forms == nil {
		return place.extra
	}

	return place.forms.own | place.extra
}

// isSilent reports whether nothing is known of what is inside of a value.
func (forms *typeForms) isSilent() bool { return forms.own&(unknownForm|parameterForm) != noForm }

// exactly is the place behind a step.
func (search *hiddenFunctionSearch) exactly(forms *typeForms, step string) placeForms {
	if forms == nil || forms.parts[step] == nil {
		return placeForms{forms: nil, extra: noForm}
	}

	return placeForms{forms: search.formsOfTypes(forms.parts[step]), extra: noForm}
}

// at is the place behind a step, or the one that takes its values: an index
// signature the elements and the named members, a rest parameter each argument.
// Below a type that says nothing everything says nothing.
func (search *hiddenFunctionSearch) at(forms *typeForms, step string) placeForms {
	switch {
	case forms == search.silent:
		return placeForms{forms: forms, extra: noForm}
	case forms == nil || forms.parts[step] != nil:
		return search.exactly(forms, step)
	case step == indexStep:
		place := search.exactly(forms, elementStep)
		place.extra |= forms.named

		return place
	case step == elementStep:
		return search.exactly(forms, indexStep)
	case strings.HasPrefix(step, parameterStep):
		return search.exactly(forms, restStep)
	default:
		return placeForms{forms: nil, extra: noForm}
	}
}

// formsPair are the forms of one place under two types. The second ones are nil
// where the second type does not have the place.
type formsPair struct{ left, right *typeForms }

// comparison looks at every place inside of the first of two types.
type comparison struct {
	// find gives the same place of the second type.
	find func(forms *typeForms, step string) placeForms
	// matches is what is looked for in the forms of a place, and matchesNamed in
	// those of the named members. It can be nil.
	matches, matchesNamed func(form, other valueForm) bool
	// alone is whether a place that the second type does not have can match.
	alone bool
}

// placeWalk is a walk through the places inside of a value. A pair of forms is
// looked at once.
type placeWalk struct {
	comparison

	search *hiddenFunctionSearch
	seen   map[formsPair]bool
	open   []formsPair
}

// anyPlace reports whether a place inside of the first type matches. A search
// that does not end counts as one that found something, which is the strict
// answer everywhere.
func (search *hiddenFunctionSearch) anyPlace(first formsPair, wanted comparison) bool {
	if len(first.left.steps) == settings.EmptyLength {
		return wanted.matchesNamed != nil && wanted.matchesNamed(first.left.named, namedOf(first.right))
	}

	walk := placeWalk{
		search: search, seen: map[formsPair]bool{first: true}, open: []formsPair{first}, comparison: wanted,
	}
	types := search.analyzer.newTypeSearch()

	for len(walk.open) > settings.EmptyLength {
		pair := walk.open[settings.FirstElement]
		walk.open = walk.open[singleArgument:]

		types.enterAll(pair.left)
		types.enterAll(pair.right)

		if types.isEndless() || len(walk.seen) > settings.MaximumSearchedTypes || walk.matchesHere(pair) {
			return true
		}
	}

	return false
}

// matchesHere looks at the places that are one step away, and notes them for
// the walk.
func (walk *placeWalk) matchesHere(pair formsPair) bool {
	if walk.matchesNamed != nil && walk.matchesNamed(pair.left.named, namedOf(pair.right)) {
		return true
	}

	return slices.ContainsFunc(pair.left.steps, func(step string) bool {
		left, right := walk.search.exactly(pair.left, step), walk.find(pair.right, step)

		next := formsPair{left: left.forms, right: right.forms}
		if !walk.seen[next] && (walk.alone || right.forms != nil) {
			walk.seen[next] = true
			walk.open = append(walk.open, next)
		}

		return walk.matches(left.form(), right.form())
	})
}

func namedOf(forms *typeForms) valueForm {
	if forms == nil {
		return noForm
	}

	return forms.named
}

// loses reports whether a value can be a function under one type and
// something else under the one it gets. What is inside of a value counts in
// both directions, because it can be written under both types.
func (search *hiddenFunctionSearch) loses(from, into *typeForms) bool {
	pair := formsPair{left: from, right: into}

	known, found := search.lost[pair]
	if !found {
		known = from.own&anyForm != noForm && into.own&(objectForm|functionForm) == objectForm ||
			hidden(from.own, into.expected()) || search.losesInside(from, into) || search.losesInside(into, from)
		search.lost[pair] = known
	}

	return known
}

// expected is the form of a type that a value gets.
func (forms *typeForms) expected() valueForm {
	if forms.isSilent() {
		return unknownForm
	}

	return forms.own
}

// losesInside reports whether something inside of a value is a function under
// one of two types only.
func (search *hiddenFunctionSearch) losesInside(forms, others *typeForms) bool {
	return search.anyPlace(formsPair{left: forms, right: search.belowSilent(others)}, comparison{
		find: search.at, alone: false, matchesNamed: nil,
		matches: func(form, other valueForm) bool { return hidden(form, other) || hidden(other, form) },
	})
}

// belowSilent are the forms, or silent for a type that says nothing.
func (search *hiddenFunctionSearch) belowSilent(forms *typeForms) *typeForms {
	if forms.isSilent() {
		return search.silent
	}

	return forms
}

// hidden reports whether a value of one form can be a function that the other
// form does not name, or a member that only one of the two names.
func hidden(form, other valueForm) bool {
	return form&functionForm != noForm && other&functionForm == noForm && other != noForm ||
		form&(functionForm|objectForm) != noForm && other&openForm != noForm
}

// mixed reports whether a value, or something inside of it, can be of both
// forms.
func (search *hiddenFunctionSearch) mixed(forms *typeForms, form, other valueForm) bool {
	question := mixedForms{forms: forms, form: form, other: other}

	known, found := search.mixes[question]
	if !found {
		both := func(place, _ valueForm) bool { return place&form != noForm && place&other != noForm }
		known = both(forms.own, noForm) || search.anyPlace(formsPair{left: forms, right: nil},
			comparison{find: search.exactly, alone: true, matches: both, matchesNamed: nil})
		search.mixes[question] = known
	}

	return known
}

// mixedForms is a question for mixed.
type mixedForms struct {
	forms       *typeForms
	form, other valueForm
}

// hasForm reports whether a value or something inside of it can have a form.
func (search *hiddenFunctionSearch) hasForm(forms *typeForms, form valueForm) bool {
	has := func(place, _ valueForm) bool { return place&form != noForm }

	return has(forms.own, noForm) || search.anyPlace(formsPair{left: forms, right: nil},
		comparison{find: search.exactly, alone: true, matches: has, matchesNamed: has})
}

// becomesObject reports whether something inside of a value has the type any
// under one of two types and is an object under the other one.
func (search *hiddenFunctionSearch) becomesObject(forms, others *typeForms) bool {
	return search.anyPlace(formsPair{left: forms, right: others}, comparison{
		find: search.exactly, alone: false, matches: anyIsObject, matchesNamed: anyIsObject,
	})
}

func anyIsObject(form, other valueForm) bool {
	return form&anyForm != noForm && other&objectForm != noForm
}

// differs reports whether a function stands in one of two types where the
// other one has an object.
func (search *hiddenFunctionSearch) differs(left, right *typeForms) bool {
	both := func(form, other valueForm) bool {
		return (form|other)&functionForm != noForm && (form|other)&objectForm != noForm
	}

	return both(left.own, right.own) || search.anyPlace(formsPair{left: left, right: right},
		comparison{find: search.exactly, alone: true, matches: both, matchesNamed: both})
}

func (search *hiddenFunctionSearch) formsOf(node *shimast.Node) *typeForms {
	return search.forms(search.analyzer.checker.GetTypeAtLocation(node))
}

func (search *hiddenFunctionSearch) forms(current *shimchecker.Type) *typeForms {
	forms := search.formsOfType(current)

	if !search.searched[current] {
		search.searched[current] = true
		search.collectMembers(current)
	}

	return forms
}

// formsOfTypes are the forms of a value that can have each of some types.
func (search *hiddenFunctionSearch) formsOfTypes(types []*shimchecker.Type) *typeForms {
	if len(types) == singleArgument {
		return search.formsOfType(types[settings.FirstElement])
	}

	ordered := slices.Clone(types)
	slices.SortFunc(ordered, func(left, right *shimchecker.Type) int { return typeNumber(left) - typeNumber(right) })
	ordered = slices.Compact(ordered)

	var key strings.Builder
	for _, current := range ordered {
		key.WriteString(strconv.Itoa(typeNumber(current)) + settings.Space)
	}

	known, found := search.together[key.String()]
	if !found {
		known = search.newForms(ordered)
		search.together[key.String()] = known
	}

	return known
}

// typeNumber is the number the checker gives a type. No type is none.
func typeNumber(current *shimchecker.Type) int {
	if current == nil {
		return settings.EmptyLength
	}

	return int(current.Id())
}

func (search *hiddenFunctionSearch) formsOfType(current *shimchecker.Type) *typeForms {
	known, found := search.known[current]
	if !found {
		known = search.newForms([]*shimchecker.Type{current})
		search.known[current] = known
	}

	return known
}

func (search *hiddenFunctionSearch) newForms(types []*shimchecker.Type) *typeForms {
	forms := newTypeForms()
	forms.types = types

	for _, current := range types {
		search.collectForms(forms, current)
	}

	return forms
}

// collectForms adds the form of a type, and the types that are inside of it.
func (search *hiddenFunctionSearch) collectForms(forms *typeForms, current *shimchecker.Type) {
	forms.own |= search.ownForm(current)

	switch {
	case unspokenForm(current) != noForm || search.isFunctionByParts(current):
	case current.Flags()&shimchecker.TypeFlagsUnionOrIntersection != noFlags:
		for _, part := range current.Types() {
			search.collectForms(forms, part)
		}
	case current.Flags()&shimchecker.TypeFlagsObject != noFlags:
		search.collectParts(forms, current)
	default:
	}
}

// ownForm is the form of a value of a type, without what is inside of it.
func (search *hiddenFunctionSearch) ownForm(current *shimchecker.Type) valueForm {
	form, found := search.own[current]
	if !found {
		form = search.findOwnForm(current)
		search.own[current] = form
	}

	return form
}

func (search *hiddenFunctionSearch) findOwnForm(current *shimchecker.Type) valueForm {
	unspoken := unspokenForm(current)

	switch {
	case unspoken != noForm:
		return unspoken
	case search.isFunctionByParts(current):
		return functionForm
	case current.Flags()&shimchecker.TypeFlagsUnionOrIntersection != noFlags:
		form := noForm
		for _, part := range current.Types() {
			form |= search.ownForm(part)
		}

		return form
	case current.Flags()&shimchecker.TypeFlagsInstantiable != noFlags:
		return search.parameterForm(current)
	case current.Flags()&shimchecker.TypeFlagsObject != noFlags:
		return search.objectForm(current)
	default:
		return noForm
	}
}

// isFunctionByParts reports whether a type is an intersection that can be called.
func (search *hiddenFunctionSearch) isFunctionByParts(current *shimchecker.Type) bool {
	return current.Flags()&shimchecker.TypeFlagsIntersection != noFlags && search.isFunction(current)
}

// unspokenForm is the form of a type that says nothing about its value, or
// noForm for another type. A function can return a value although its type says
// void.
func unspokenForm(current *shimchecker.Type) valueForm {
	const unspoken = shimchecker.TypeFlagsUnknown | shimchecker.TypeFlagsNonPrimitive | shimchecker.TypeFlagsVoid

	switch {
	case current == nil || current.Flags()&shimchecker.TypeFlagsAny != noFlags:
		return unknownForm | anyForm
	case current.Flags()&unspoken != noFlags:
		return unknownForm
	default:
		return noForm
	}
}

func (search *hiddenFunctionSearch) parameterForm(current *shimchecker.Type) valueForm {
	if constraint := search.analyzer.checker.GetBaseConstraintOfType(current); constraint != nil {
		if constraint.Flags()&(referenceFlags|shimchecker.TypeFlagsUnionOrIntersection) == noFlags {
			return noForm
		}

		if search.isFunction(constraint) {
			return functionForm
		}
	}

	return parameterForm
}

func (search *hiddenFunctionSearch) objectForm(current *shimchecker.Type) valueForm {
	checker := search.analyzer.checker

	switch {
	case search.isFunction(current):
		return functionForm
	case len(shimchecker.Checker_getPropertiesOfType(checker, current)) == settings.EmptyLength &&
		len(shimchecker.Checker_getIndexInfosOfType(checker, current)) == settings.EmptyLength:
		return unknownForm
	default:
		return objectForm
	}
}

// collectParts adds what is inside of an object or a function.
func (search *hiddenFunctionSearch) collectParts(forms *typeForms, current *shimchecker.Type) {
	form := search.ownForm(current)
	if form == functionForm {
		for _, signature := range search.analyzer.callSignatures(current) {
			search.collectSignature(forms, signature)
		}

		return
	}

	if form == objectForm {
		forms.named |= search.namedForm(current)
	}

	for _, held := range search.elementTypes(current) {
		forms.addPart(elementStep, held)
	}

	for _, held := range search.indexTypes(current) {
		forms.addPart(indexStep, held)
	}
}

// collectSignature adds what a function of the project gets and returns.
func (search *hiddenFunctionSearch) collectSignature(forms *typeForms, signature *shimchecker.Signature) {
	checker := search.analyzer.checker

	forms.addPart(resultStep, shimchecker.Checker_getReturnTypeOfSignature(checker, signature))

	for index, parameter := range signature.Parameters() {
		declared := shimchecker.Checker_getTypeOfSymbol(checker, parameter)

		if declaration := parameter.ValueDeclaration(); declaration == nil || !isRestParameter(declaration) {
			forms.addPart(parameterStep+strconv.Itoa(index), declared)

			continue
		}

		for _, held := range search.elementTypes(declared) {
			forms.addPart(restStep, held)
		}
	}
}

func isRestParameter(declaration *shimast.Node) bool {
	return declaration.Kind == shimast.KindParameter && declaration.AsParameterDeclaration().DotDotDotToken != nil
}

// elementTypes are the types of the values that an object of the library holds.
func (search *hiddenFunctionSearch) elementTypes(current *shimchecker.Type) []*shimchecker.Type {
	if !search.analyzer.isArrayLike(current) && !inStandardLibrary(current.Symbol()) {
		return nil
	}

	held := search.analyzer.typeArguments(current)
	if len(held) == settings.EmptyLength || current.Symbol() == nil ||
		!strings.Contains(current.Symbol().Name(), "Itera") {
		return held
	}

	// What an iterator returns and gets is any when nobody says it, and a value
	// of the type any is found where it is used.
	return append(slices.Clone(held[:singleArgument]), slices.DeleteFunc(slices.Clone(held[singleArgument:]),
		func(other *shimchecker.Type) bool { return other.Flags()&shimchecker.TypeFlagsAny != noFlags })...)
}

// indexTypes are the types that the index signatures of an object give.
func (search *hiddenFunctionSearch) indexTypes(current *shimchecker.Type) []*shimchecker.Type {
	if len(search.elementTypes(current)) > settings.EmptyLength {
		return nil
	}

	signatures := shimchecker.Checker_getIndexInfosOfType(search.analyzer.checker, current)
	types := make([]*shimchecker.Type, len(signatures))

	for index, signature := range signatures {
		types[index] = signature.ValueType()
	}

	return types
}

// namedForm is the form of the named members of an object. An object literal has
// the members of its type and no other ones.
func (search *hiddenFunctionSearch) namedForm(current *shimchecker.Type) valueForm {
	if len(search.elementTypes(current))+len(search.indexTypes(current)) > settings.EmptyLength {
		return noForm
	}

	if !isWholeLiteral(current.Symbol()) {
		return openForm
	}

	form := noForm
	for _, property := range shimchecker.Checker_getPropertiesOfType(search.analyzer.checker, current) {
		form |= search.ownForm(shimchecker.Checker_getTypeOfSymbol(search.analyzer.checker, property))
	}

	return form
}

// isWholeLiteral reports whether a type is that of an object literal that
// takes no members from another object.
func isWholeLiteral(symbol *shimast.Symbol) bool {
	if symbol == nil || len(symbol.Declarations()) != singleArgument {
		return false
	}

	literal := symbol.Declarations()[settings.FirstElement]

	return literal.Kind == shimast.KindObjectLiteralExpression && !slices.ContainsFunc(
		literal.Properties(), func(member *shimast.Node) bool { return member.Kind == shimast.KindSpreadAssignment })
}

// isFunction reports whether a type is that of a function or a class, or the
// type Function itself, which has no signature.
func (search *hiddenFunctionSearch) isFunction(current *shimchecker.Type) bool {
	if current.Flags()&shimchecker.TypeFlagsUnion != noFlags {
		return slices.ContainsFunc(current.Types(), search.isFunction)
	}

	checker := search.analyzer.checker
	bind := checker.GetPropertyOfType(current, bindMethod)

	return search.analyzer.isCallableType(current) || bind != nil && inStandardLibrary(bind) ||
		len(shimchecker.Checker_getSignaturesOfType(
			checker, current, shimchecker.SignatureKindConstruct)) > settings.EmptyLength
}
