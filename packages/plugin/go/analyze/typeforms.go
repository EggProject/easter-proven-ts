package analyze

import (
	"maps"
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
	elementStep   = "element "
	indexStep     = "index "
	resultStep    = "result "
	parameterStep = "parameter "
	// restStep goes to each argument that a rest parameter takes.
	restStep = "rest "
	// namedStep goes to the named members of an object. They are what an index
	// signature gives as its elements.
	namedStep = "named "
)

// typeForms are the forms of a type, under the empty path, and those of the
// types inside of it.
type typeForms map[string]valueForm

// loses reports whether a value can be a function under one type and
// something else under the one it gets. What is inside of a value counts in
// both directions, because it can be written under both types.
func loses(from, into typeForms) bool {
	if from[""]&anyForm != noForm && into[""]&(objectForm|functionForm) == objectForm {
		return true
	}

	return hidden(from[""], into.at("")) || from.losesInside(into) || into.losesInside(from)
}

// losesInside reports whether something inside of a value is a function under
// one of two types only.
func (forms typeForms) losesInside(others typeForms) bool {
	for path, form := range forms {
		if path == "" || strings.HasSuffix(path, namedStep) {
			continue
		}

		if other := others.at(path); hidden(form, other) || hidden(other, form) {
			return true
		}
	}

	return false
}

// hidden reports whether a value of one form can be a function that the other
// form does not name, or a member that only one of the two names.
func hidden(form, other valueForm) bool {
	return form&functionForm != noForm && other&functionForm == noForm && other != noForm ||
		form&(functionForm|objectForm) != noForm && other&openForm != noForm
}

// at is the form under a path. Below a type that says nothing everything says
// nothing.
func (forms typeForms) at(path string) valueForm {
	if forms[""]&(unknownForm|parameterForm) != noForm {
		return unknownForm
	}

	if form, found := forms[path]; found {
		return form
	}

	if outer, isIndex := strings.CutSuffix(path, indexStep); isIndex {
		return forms[outer+elementStep] | forms[outer+namedStep]
	}

	if outer, isElement := strings.CutSuffix(path, elementStep); isElement {
		return forms[outer+indexStep]
	}

	if place := strings.LastIndex(path, parameterStep); place >= settings.FirstElement {
		return forms[path[:place]+restStep]
	}

	return noForm
}

// mixed reports whether a type can be of both forms.
func (forms typeForms) mixed(form, other valueForm) bool {
	for path, found := range forms {
		if !strings.HasSuffix(path, namedStep) && found&form != noForm && found&other != noForm {
			return true
		}
	}

	return false
}

func (forms typeForms) hasForm(form valueForm) bool {
	for _, found := range forms {
		if found&form != noForm {
			return true
		}
	}

	return false
}

// inside are the forms without that of the value itself, which loses compares.
func (forms typeForms) inside() typeForms {
	inner := maps.Clone(forms)
	delete(inner, "")

	return inner
}

// becomesObject reports whether something has the type any under one of two
// types and is an object under the other one.
func (forms typeForms) becomesObject(others typeForms) bool {
	for path, form := range forms {
		if form&anyForm != noForm && others[path]&objectForm != noForm {
			return true
		}
	}

	return false
}

// differs reports whether a function stands in one of two types where the
// other one has an object.
func differs(left, right typeForms) bool {
	for path, form := range left {
		both := form | right[path]
		if both&functionForm != noForm && both&objectForm != noForm {
			return true
		}
	}

	return false
}

func (search *hiddenFunctionSearch) formsOf(node *shimast.Node) typeForms {
	return search.forms(search.analyzer.checker.GetTypeAtLocation(node))
}

func (search *hiddenFunctionSearch) forms(current *shimchecker.Type) typeForms {
	if known, found := search.known[current]; found {
		return known
	}

	forms := typeForms{}
	search.steps = noSteps
	search.collectForms(forms, "", current, nil)
	search.known[current] = forms
	search.collectMembers(current)

	return forms
}

// collectForms adds the forms of a type. A type that is inside of itself, or
// that a search does not get to the end of, can be everything there.
func (search *hiddenFunctionSearch) collectForms(
	forms typeForms, path string, current *shimchecker.Type, outer []*shimchecker.Type,
) {
	unspoken := unspokenForm(current)

	switch {
	case unspoken != noForm:
		forms[path] |= unspoken
	case search.isLeft(current, outer):
		forms[path] |= functionForm | objectForm
	case search.isFunctionByParts(current):
		forms[path] |= functionForm
	case current.Flags()&shimchecker.TypeFlagsUnionOrIntersection != noFlags:
		for _, part := range current.Types() {
			search.collectForms(forms, path, part, outer)
		}
	case current.Flags()&shimchecker.TypeFlagsInstantiable != noFlags:
		forms[path] |= search.parameterForm(current)
	case current.Flags()&shimchecker.TypeFlagsObject != noFlags:
		search.collectObjectForms(forms, path, current, append(slices.Clone(outer), current))
	default:
	}
}

// isLeft counts one more type and reports whether the search does not go into
// it. A number or a literal has nothing inside, so it does not count: a union
// can have a hundred thousand of them.
func (search *hiddenFunctionSearch) isLeft(current *shimchecker.Type, outer []*shimchecker.Type) bool {
	const entered = shimchecker.TypeFlagsObject | shimchecker.TypeFlagsUnionOrIntersection |
		shimchecker.TypeFlagsInstantiable

	if current.Flags()&entered == noFlags {
		return false
	}

	search.steps++

	return search.steps > settings.MaximumFormSteps || slices.Contains(outer, current) ||
		isDeeplyNested(current, outer)
}

// isDeeplyNested reports whether a type has more types of its own declaration
// around it, each made later than the one before: Pipe<Pipe<Pipe<...>>> never
// ends. The checker of TypeScript has the same rule (isDeeplyNestedType). A
// type that the source writes is not made by such a declaration, and one with
// an alias is another type than one with another alias.
func isDeeplyNested(current *shimchecker.Type, outer []*shimchecker.Type) bool {
	var previous *shimchecker.Type

	around := settings.EmptyLength

	for _, container := range outer {
		if comesFromOneDeclaration(container, current) && (previous == nil || container.Id() > previous.Id()) {
			previous = container
			around++
		}
	}

	return around >= settings.MaximumNestedTypes
}

// comesFromOneDeclaration reports whether one declaration can have made both
// types while it was put into itself.
func comesFromOneDeclaration(left, right *shimchecker.Type) bool {
	const written = shimchecker.ObjectFlagsFromTypeNode

	return left.Symbol() != nil && left.Symbol() == right.Symbol() && aliasOf(left) == aliasOf(right) &&
		(left.ObjectFlags()|right.ObjectFlags())&written == noFlags
}

// aliasOf is the name the project gives a type, or nil.
func aliasOf(current *shimchecker.Type) *shimast.Symbol {
	if current.Alias() == nil {
		return nil
	}

	return current.Alias().Symbol()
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

func (search *hiddenFunctionSearch) collectObjectForms(
	forms typeForms, path string, current *shimchecker.Type, outer []*shimchecker.Type,
) {
	checker := search.analyzer.checker

	switch {
	case search.isFunction(current):
		forms[path] |= functionForm
		search.collectSignatures(forms, path, current, outer)

		return
	case len(shimchecker.Checker_getPropertiesOfType(checker, current)) == settings.EmptyLength &&
		len(shimchecker.Checker_getIndexInfosOfType(checker, current)) == settings.EmptyLength:
		forms[path] |= unknownForm
	default:
		forms[path] |= objectForm
		search.collectNamed(forms, path, current)
	}

	for _, held := range search.elementTypes(current) {
		search.collectForms(forms, path+elementStep, held, outer)
	}

	for _, held := range search.indexTypes(current) {
		search.collectForms(forms, path+indexStep, held, outer)
	}
}

// collectSignatures adds what a function of the project gets and returns.
func (search *hiddenFunctionSearch) collectSignatures(
	forms typeForms, path string, current *shimchecker.Type, outer []*shimchecker.Type,
) {
	checker := search.analyzer.checker

	for _, signature := range search.analyzer.callSignatures(current) {
		search.collectForms(
			forms, path+resultStep, shimchecker.Checker_getReturnTypeOfSignature(checker, signature), outer)

		for index, parameter := range signature.Parameters() {
			search.collectParameter(forms, path, index, parameter, outer)
		}
	}
}

func (search *hiddenFunctionSearch) collectParameter(
	forms typeForms, path string, index int, parameter *shimast.Symbol, outer []*shimchecker.Type,
) {
	declared := shimchecker.Checker_getTypeOfSymbol(search.analyzer.checker, parameter)

	if declaration := parameter.ValueDeclaration(); declaration == nil || !isRestParameter(declaration) {
		search.collectForms(forms, path+parameterStep+strconv.Itoa(index)+" ", declared, outer)

		return
	}

	for _, held := range search.elementTypes(declared) {
		search.collectForms(forms, path+restStep, held, outer)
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

// collectNamed adds the form of the named members of an object. An object
// literal has the members of its type and no other ones.
func (search *hiddenFunctionSearch) collectNamed(forms typeForms, path string, current *shimchecker.Type) {
	if len(search.elementTypes(current))+len(search.indexTypes(current)) > settings.EmptyLength {
		return
	}

	if !isWholeLiteral(current.Symbol()) {
		forms[path+namedStep] |= openForm

		return
	}

	for _, property := range shimchecker.Checker_getPropertiesOfType(search.analyzer.checker, current) {
		member := typeForms{}
		search.collectForms(member, "", shimchecker.Checker_getTypeOfSymbol(search.analyzer.checker, property),
			[]*shimchecker.Type{current})
		forms[path+namedStep] |= member[""]
	}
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
