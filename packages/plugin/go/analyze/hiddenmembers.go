package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// namedMember is a member as one type names it.
type namedMember struct {
	forms    *typeForms
	owner    *shimchecker.Type
	optional bool
}

// namedMembers are the members of one name. Only one that holds a function or a
// value of the type any, a telling one, can contradict another one, so two that
// do not are never compared: a table can have thousands of them.
type namedMembers struct{ all, telling []namedMember }

// collectMembers adds the members of a type to those that other types have
// under the same names. The type of this is a type parameter, too.
func (search *hiddenFunctionSearch) collectMembers(current *shimchecker.Type) {
	const withMembers = shimchecker.TypeFlagsObject | shimchecker.TypeFlagsIntersection

	switch {
	case current == nil:
	case current.Flags()&shimchecker.TypeFlagsInstantiable != noFlags:
		if constraint := search.analyzer.checker.GetBaseConstraintOfType(current); constraint != current {
			search.collectMembers(constraint)
		}
	case current.Flags()&shimchecker.TypeFlagsUnion != noFlags:
		for _, part := range current.Types() {
			search.forms(part)
		}
	case current.Flags()&withMembers != noFlags:
		search.addMembers(current)
	default:
	}
}

// addMembers adds the members that a type of the project names. Only functions
// of the project are looked for, so a member of the library does not count.
func (search *hiddenFunctionSearch) addMembers(owner *shimchecker.Type) {
	for _, property := range shimchecker.Checker_getPropertiesOfType(search.analyzer.checker, owner) {
		if !inStandardLibrary(property) {
			search.addMember(owner, property)
		}
	}
}

func (search *hiddenFunctionSearch) addMember(owner *shimchecker.Type, property *shimast.Symbol) {
	member := namedMember{
		forms: search.formsOfType(shimchecker.Checker_getTypeOfSymbol(search.analyzer.checker, property)),
		owner: owner, optional: property.Flags()&shimast.SymbolFlagsOptional != noFlags,
	}

	if !search.hasForm(member.forms, functionForm|objectForm|anyForm) {
		return
	}

	if search.mixed(member.forms, functionForm, objectForm) {
		search.conflict = true
	}

	known := search.members[property.Name()]
	compared := known.telling

	if search.hasForm(member.forms, functionForm|anyForm) {
		compared = known.all
		known.telling = append(known.telling, member)
	}

	for _, other := range compared {
		search.compareMember(member, other)
	}

	known.all = append(known.all, member)
	search.members[property.Name()] = known
}

// compareMember compares a member with what another type says of the same name.
func (search *hiddenFunctionSearch) compareMember(member, other namedMember) {
	if anyIsObject(member.forms.own, other.forms.own) || anyIsObject(other.forms.own, member.forms.own) ||
		search.becomesObject(member.forms, other.forms) || search.becomesObject(other.forms, member.forms) {
		search.asserts = true
	}

	if !search.differs(member.forms, other.forms) {
		return
	}

	search.unrelated = true

	if search.sharesObject(member, other) || search.sharesObject(other, member) {
		search.conflict = true
	}
}

// sharesObject reports whether the compiler lets one object have the types of
// two owners of a member. An assignment never adds a member that the new type
// requires, so all that one type requires is named in the other one, unless
// the member was left out and came back as an optional one.
func (search *hiddenFunctionSearch) sharesObject(seen, held namedMember) bool {
	if seen.optional && held.optional {
		return true
	}

	if seen.forms.own&functionForm != noForm && held.forms.own&functionForm == noForm && !seen.optional {
		// An object never becomes a function: the compiler compares them.
		return false
	}

	return all(shimchecker.Checker_getPropertiesOfType(search.analyzer.checker, seen.owner),
		func(property *shimast.Symbol) bool {
			return property.Flags()&shimast.SymbolFlagsOptional != noFlags ||
				search.analyzer.checker.GetPropertyOfType(held.owner, property.Name()) != nil
		})
}

// assertsType reports whether an expression gives an object a type that the
// compiler does not compare with the type it has.
func (search *hiddenFunctionSearch) assertsType(node *shimast.Node) bool {
	return assertedType(node) != nil && !search.analyzer.parsesText(skipOuter(node)) &&
		!search.analyzer.checker.IsTypeAssignableTo(
			search.analyzer.checker.GetTypeAtLocation(skipOuter(node)), search.analyzer.checker.GetTypeAtLocation(node))
}

// loosens reports whether an object can get a member here that its type does
// not name, or a function another object as its this.
func (search *hiddenFunctionSearch) loosens(node *shimast.Node) bool {
	switch node.Kind {
	case shimast.KindIdentifier:
		return node.Text() == prototypeName
	case shimast.KindStringLiteral, shimast.KindNoSubstitutionTemplateLiteral:
		return nameText(node) == prototypeName
	case shimast.KindBindingElement:
		return search.takesFunction(node)
	case shimast.KindSpreadAssignment:
		return search.holdsFunctions(node.Expression())
	case shimast.KindPropertyAccessExpression, shimast.KindElementAccessExpression:
		return search.detaches(node)
	default:
		return search.guards(node)
	}
}

// takesFunction reports whether a pattern takes a function out of an object. One
// of the library counts only when it writes members.
func (search *hiddenFunctionSearch) takesFunction(element *shimast.Node) bool {
	if !search.isLibraryFunction(element) {
		return search.formsOf(element).own&functionForm != noForm
	}

	return slices.ContainsFunc(search.analyzer.callSignatures(search.analyzer.checker.GetTypeAtLocation(element)),
		func(signature *shimchecker.Signature) bool { return isObjectWriter(signature.Declaration()) })
}

// guards reports whether a function is declared with a type predicate that the
// type of its parameter does not prove.
func (search *hiddenFunctionSearch) guards(function *shimast.Node) bool {
	predicate := predicateOf(function)
	if predicate == nil || predicate.AsTypePredicateNode().Type == nil {
		return false
	}

	narrowed := search.analyzer.checker.GetTypeAtLocation(predicate.AsTypePredicateNode().Type)

	return !slices.ContainsFunc(function.Parameters(), func(parameter *shimast.Node) bool {
		return namesParameter(predicate.AsTypePredicateNode().ParameterName, parameter) &&
			search.analyzer.checker.IsTypeAssignableTo(search.analyzer.checker.GetTypeAtLocation(parameter), narrowed)
	})
}

func namesParameter(name, parameter *shimast.Node) bool {
	return name.Kind == shimast.KindIdentifier && parameter.Name().Kind == shimast.KindIdentifier &&
		parameter.Name().Text() == name.Text()
}

// detaches reports whether a member access takes a function from its object
// without a call, or names a function of the library that writes members.
func (search *hiddenFunctionSearch) detaches(access *shimast.Node) bool {
	if search.formsOf(access).own&functionForm == noForm {
		return false
	}

	place := placeOf(access)
	called := place.Parent.Kind == shimast.KindCallExpression && place.Parent.Expression() == place

	symbol := search.analyzer.valueSymbol(memberNameOf(access))
	if !inStandardLibrary(symbol) {
		return !called && !isAssignedTarget(place)
	}

	return isObjectWriter(symbol.Declarations()[settings.FirstElement]) &&
		(!called || !search.fillsLiteral(place.Parent))
}

// placeOf is an expression with the parentheses and the ! around it.
func placeOf(expression *shimast.Node) *shimast.Node {
	for expression.Parent.Kind == shimast.KindParenthesizedExpression ||
		expression.Parent.Kind == shimast.KindNonNullExpression {
		expression = expression.Parent
	}

	return expression
}

// isObjectWriter reports whether a declaration is that of a function of Object
// or Reflect that gives an object members or a prototype that its type does not
// name.
func isObjectWriter(declaration *shimast.Node) bool {
	function := standardFunctionOf(declaration)

	return slices.Contains([]string{objectConstructor, reflectNamespace}, function.owner) && slices.Contains([]string{
		assignMethod, definePropertyMethod, definePropertiesMethod, setPrototypeMethod, setMethod, createMethod,
		"construct",
	}, function.name)
}

// fillsLiteral reports whether a call of Object.assign writes only into an
// object that is made for it, and no function that uses its this.
func (search *hiddenFunctionSearch) fillsLiteral(call *shimast.Node) bool {
	arguments := call.Arguments()

	return writerName(calleeOf(call)) == assignMethod && len(arguments) > settings.EmptyLength &&
		skipOuter(arguments[settings.FirstElement]).Kind == shimast.KindObjectLiteralExpression &&
		!slices.ContainsFunc(arguments[singleArgument:], search.holdsFunctions)
}

// holdsFunctions reports whether an object can have a member of the project
// that is a function.
func (search *hiddenFunctionSearch) holdsFunctions(object *shimast.Node) bool {
	current := search.analyzer.checker.GetTypeAtLocation(object)

	return slices.ContainsFunc(shimchecker.Checker_getPropertiesOfType(search.analyzer.checker, current),
		func(property *shimast.Symbol) bool {
			return !inStandardLibrary(property) && search.forms(
				shimchecker.Checker_getTypeOfSymbol(search.analyzer.checker, property)).own&functionForm != noForm
		})
}
