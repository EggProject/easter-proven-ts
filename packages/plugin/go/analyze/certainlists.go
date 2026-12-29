package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// originSearch looks for where the value of an expression comes from.
type originSearch struct {
	analyzer *Analyzer
	// fields are the fields that are looked at: one that gets a value made from its own one
	// is as certain as its other values.
	fields map[*shimast.Symbol]bool
}

// isCertainList reports whether an expression gives a list or a text of the language, and not
// only a value with the type of one: a class of the program can have that type and a length of
// its own. The library or a literal makes it, or the function checks it at its entry.
func (analyzer *Analyzer) isCertainList(expression *shimast.Node) bool {
	search := &originSearch{analyzer: analyzer, fields: map[*shimast.Symbol]bool{}}

	return analyzer.hasLengthOfList(expression) && search.isCertain(expression)
}

func (search *originSearch) isCertain(expression *shimast.Node) bool {
	if outerAssertion(expression) != nil {
		return false
	}

	expression = skipOuter(expression)

	switch expression.Kind {
	case shimast.KindArrayLiteralExpression, shimast.KindTemplateExpression, shimast.KindStringLiteral,
		shimast.KindNoSubstitutionTemplateLiteral:
		return true
	case shimast.KindNewExpression:
		return search.analyzer.isPlainList(expression)
	case shimast.KindCallExpression:
		return search.isCertainCall(expression)
	case shimast.KindConditionalExpression:
		branches := expression.AsConditionalExpression()

		return search.isCertain(branches.WhenTrue) && search.isCertain(branches.WhenFalse)
	case shimast.KindPropertyAccessExpression:
		return search.isCertainField(expression)
	case shimast.KindIdentifier:
		return search.isCertainName(expression)
	default:
		return false
	}
}

// isCertainCall is isCertain for a call: a method such as map gives a list of the class of its
// own list.
func (search *originSearch) isCertainCall(call *shimast.Node) bool {
	if !search.analyzer.makesList(call) {
		return false
	}

	receiver := skipOuter(call.Expression()).Expression()
	given := search.analyzer.checker.GetTypeAtLocation(receiver)

	return !search.analyzer.isArrayLike(given) || search.isCertain(receiver)
}

func (search *originSearch) isCertainName(name *shimast.Node) bool {
	symbol := search.analyzer.namedVariable(name)
	if symbol == nil || symbol.ValueDeclaration() == nil || search.analyzer.isGivenAgain(symbol) {
		return false
	}

	declaration := symbol.ValueDeclaration()
	if declaration.Kind == shimast.KindParameter {
		return search.analyzer.checksList(declaration) && runsBehindEntry(name, declaration)
	}

	// The value stands in front of the name, so the search goes only back.
	return isNamedConstant(declaration) && sourceFileOf(declaration) == sourceFileOf(name) &&
		declaration.End() <= name.Pos() && search.isCertain(declaration.Initializer())
}

// isGivenAgain reports whether something can give a variable another value after its declaration.
// It asks the index of the names, so many lengths in one file cost one walk through the project.
func (analyzer *Analyzer) isGivenAgain(symbol *shimast.Symbol) bool {
	places, isKnown := analyzer.placesNaming(symbol)

	return !isKnown || len(symbol.Declarations()) != singleDeclaration ||
		slices.ContainsFunc(places, func(place *shimast.Node) bool {
			return place.Parent != symbol.ValueDeclaration() && isWriteTarget(place)
		})
}

// isCertainField is isCertain for this.name, with a field that only the program writes: every
// value that it gets is certain, and no class that extends this one gives it another one.
func (search *originSearch) isCertainField(access *shimast.Node) bool {
	symbol := search.analyzer.checker.GetSymbolAtLocation(access.Name())
	if access.Expression().Kind != shimast.KindThisKeyword || symbol == nil ||
		!search.analyzer.isWrittenInside(symbol.ValueDeclaration()) {
		return false
	}

	if search.fields[symbol] {
		return true
	}

	search.fields[symbol] = true

	return search.analyzer.everyUse(symbol, search.givesCertain) &&
		!slices.ContainsFunc(search.analyzer.objectsOf(access), search.isOtherObject)
}

// isWrittenInside reports whether a field is one of a class that no code outside of the
// program can write or declare again.
func (analyzer *Analyzer) isWrittenInside(field *shimast.Node) bool {
	if field == nil || field.Kind != shimast.KindPropertyDeclaration || !analyzer.isProjectFile(sourceFileOf(field)) ||
		!isInstanceField(field) {
		return false
	}

	return field.Name().Kind == shimast.KindPrivateIdentifier ||
		field.ModifierFlags()&shimast.ModifierFlagsPrivate != noFlags ||
		isClass(field.Parent) && analyzer.onlyNameOfClass(field.Parent)
}

// onlyNameOfClass reports whether no code outside of the program can name a class.
func (analyzer *Analyzer) onlyNameOfClass(class *shimast.Node) bool {
	return class.Kind == shimast.KindClassDeclaration && class.Name() != nil && !analyzer.isVisibleOutside(class)
}

// givesCertain reports whether a mention of a field reads it, or gives it a certain list.
func (search *originSearch) givesCertain(mention *shimast.Node) bool {
	if declaration := mention.Parent; declaration.Kind == shimast.KindPropertyDeclaration {
		return declaration.Initializer() == nil || search.isCertain(declaration.Initializer())
	}

	target := mention.Parent
	if !isMemberAccess(target) || !isWriteTarget(target) {
		return isMemberAccess(target)
	}

	assignment := withOuter(target).Parent

	return isPlainAssignment(assignment) && search.isCertain(assignment.AsBinaryExpression().Right)
}

// isOtherObject reports whether an object of the program is no list.
func (search *originSearch) isOtherObject(held *entity) bool {
	if held.isGiven() || held.node == nil {
		return !held.isGiven()
	}

	return held.node.Kind != shimast.KindArrayLiteralExpression &&
		(held.node.Kind != shimast.KindCallExpression || !search.analyzer.callsStandardLibrary(held.node))
}

// checksList reports whether the check at the entry of a function makes sure that a parameter
// is what its type says, as far as a list and a text are concerned: a test such as
// Array.isArray(value) then leaves nothing else that has the type of a list.
func (analyzer *Analyzer) checksList(declaration *shimast.Node) bool {
	parameter := declaration.AsParameterDeclaration()
	if parameter.DotDotDotToken != nil {
		return declaration.Name().Kind == shimast.KindIdentifier
	}

	return parameter.Type != nil && declaration.Name().Kind == shimast.KindIdentifier &&
		holdsNoOtherObject(analyzer.shapeOf(parameter.Type))
}

// holdsNoOtherObject reports whether the check of a type lets no object pass that is no list.
func holdsNoOtherObject(checked *shape) bool {
	switch checked.kind {
	case shapeArray, shapeTuple, shapeLiteral, shapeTypeof:
		return true
	case shapeScalar:
		return checked.contract.DefinitionError == nil
	case shapeUnion:
		return len(checked.members) > settings.EmptyLength && all(checked.members, holdsNoOtherObject)
	default:
		return false
	}
}
