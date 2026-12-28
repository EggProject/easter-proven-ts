package analyze

import (
	"maps"
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// A variable without an annotation has one TypeScript type, but the values that
// it gets can have different conditions: let box = first; box = second. Its type
// is the union of the types of all of them. A value can be made of the variable
// itself (current = current.next), or of another one that is made of it, so the
// types of all these variables are worked out together: each round knows the
// values of the round before, and the types only grow until a round adds none.

// variableTypes are the types of the values of a variable that are known so far.
type variableTypes struct {
	parts []*shape
	// unknown marks a variable with a value that the plugin does not follow.
	unknown bool
}

// storedValue is one value of a variable: what its declaration gives it, an
// expression that is assigned to it, or, without one, what a pattern or a loop gives to
// the target.
type storedValue struct {
	expression *shimast.Node
	target     *shimast.Node
	isInitial  bool
	// isElement marks what is put into a list that starts as [].
	isElement bool
}

// assignedVariables are the variables that get more than one value.
type assignedVariables struct {
	// settled are the types of the variables that are worked out, nil for one
	// that is not known.
	settled map[*shimast.Node]*shape
	// growing are the variables that are being worked out, and order has them in
	// the order in which they were met.
	growing map[*shimast.Node]*variableTypes
	// values are what a function or a file assigns to each variable.
	values map[*shimast.Node]map[*shimast.Symbol][]storedValue
	order  []*shimast.Node
	// waits is set when a type depends on a variable without a known value yet.
	waits bool
}

func newAssignedVariables() *assignedVariables {
	return &assignedVariables{
		settled: map[*shimast.Node]*shape{}, growing: nil, order: nil,
		values: map[*shimast.Node]map[*shimast.Symbol][]storedValue{}, waits: false,
	}
}

// isAssignable reports whether a declaration makes a variable that can get
// another value and has no written type, on its own or in a pattern.
func isAssignable(declaration *shimast.Node) bool {
	for declaration.Kind == shimast.KindBindingElement {
		declaration = declaration.Parent.Parent
	}

	return declaration.Kind == shimast.KindVariableDeclaration && declaration.Type() == nil &&
		!isConstantDeclaration(declaration)
}

// assignedType is the union of the types of every value of a variable, or nil
// when one of them is not known.
func (prover *prover) assignedType(declaration *shimast.Node) *shape {
	variables := prover.variables
	if known, found := variables.settled[declaration]; found {
		return known
	}

	if variables.growing != nil {
		return prover.typeSoFar(declaration)
	}

	variables.growing = map[*shimast.Node]*variableTypes{}
	variables.order = nil

	prover.typeSoFar(declaration)

	// What was worked out before stays. What a round finds counts only for it.
	// An expression that is being worked out is asked again by the values of the variable:
	// that current = current.next() waits for the variable does not say that it is not known.
	before := prover.objectTypes
	known := maps.Clone(before)

	for _, expression := range prover.resolving {
		delete(known, expression)
	}

	for rounds, grows := settings.EmptyLength, true; grows; rounds++ {
		prover.objectTypes = maps.Clone(known)
		grows = prover.growVariables()

		if rounds > prover.countOfValues() {
			prover.giveUp()
		}
	}

	prover.objectTypes = before

	for _, one := range variables.order {
		variables.settled[one] = prover.typeSoFar(one)
	}

	variables.growing = nil
	variables.waits = false

	return variables.settled[declaration]
}

// typeSoFar is the union of the types that are known of a variable that is being
// worked out. It is nil when a value is not known, or when none is known yet.
func (prover *prover) typeSoFar(declaration *shimast.Node) *shape {
	variables := prover.variables

	known, found := variables.growing[declaration]
	if !found {
		known = &variableTypes{parts: nil, unknown: false}
		variables.growing[declaration] = known
		variables.order = append(variables.order, declaration)
	}

	switch {
	case known.unknown:
		return nil
	case len(known.parts) == settings.EmptyLength:
		variables.waits = true

		return nil
	case startsEmpty(declaration):
		return prover.analyzer.newList(prover.analyzer.unionOf(prover.analyzer.differentElements(known.parts)))
	default:
		return prover.analyzer.unionOf(known.parts)
	}
}

// growVariables adds the types of the values as far as they are known, and
// reports whether anything is new. When nothing is, a variable that still has no
// type is made only of itself, and is not known.
func (prover *prover) growVariables() bool {
	variables := prover.variables
	grows := false

	// A round can meet further variables.
	for index := settings.FirstElement; index < len(variables.order); index++ {
		grows = prover.growVariable(variables.order[index]) || grows
	}

	if grows {
		return true
	}

	for _, known := range variables.growing {
		if !known.unknown && len(known.parts) == settings.EmptyLength {
			known.unknown = true
			grows = true
		}
	}

	return grows
}

// growVariable adds the types of the values of one variable.
func (prover *prover) growVariable(declaration *shimast.Node) bool {
	known := prover.variables.growing[declaration]
	if known.unknown {
		return false
	}

	size := len(known.parts)
	values := prover.valuesOf(declaration)

	for _, stored := range values {
		prover.addValue(known, declaration, stored)
	}

	if len(values) == settings.EmptyLength {
		known.unknown = true
	}

	return known.unknown || len(known.parts) > size
}

// addValue adds the type of one value, unless it waits for another variable.
func (prover *prover) addValue(known *variableTypes, declaration *shimast.Node, stored storedValue) {
	if !stored.isElement && prover.storesNewEmpty(declaration, stored) {
		return
	}

	prover.variables.waits = false

	added := prover.typeOfStored(declaration, stored)
	if added == nil {
		known.unknown = known.unknown || !prover.variables.waits

		return
	}

	for _, part := range distributed(added) {
		known.parts = prover.analyzer.appendAlike(known.parts, part)
	}
}

// typeOfStored is the type of one value of a variable, or nil when it is not known.
func (prover *prover) typeOfStored(declaration *shimast.Node, stored storedValue) *shape {
	switch {
	case stored.isElement:
		return prover.typeOfElement(stored.expression)
	case stored.isInitial:
		return prover.givenType(declaration)
	case stored.expression != nil:
		return prover.valueType(stored.expression)
	case stored.target != nil:
		return prover.typeOfTarget(stored.target)
	default:
		return nil
	}
}

// givenType is initialType, also for a value that is no object, such as null.
func (prover *prover) givenType(declaration *shimast.Node) *shape {
	if declaration.Kind == shimast.KindVariableDeclaration && declaration.Initializer() != nil {
		return prover.valueType(declaration.Initializer())
	}

	return prover.initialType(declaration)
}

func (prover *prover) valueType(expression *shimast.Node) *shape {
	if found := prover.analyzer.checker.GetTypeAtLocation(expression); !mayBeObject(found) {
		return prover.analyzer.primitiveType(found)
	}

	return prover.objectType(expression)
}

// typeOfTarget is the type of what a pattern or a loop gives to one of its targets, or nil:
// [one, two] = pair, ({ one } = held) and for (one of boxes).
func (prover *prover) typeOfTarget(target *shimast.Node) *shape {
	around := target.Parent

	switch around.Kind {
	case shimast.KindForOfStatement:
		return prover.elementTypeOf(prover.objectType(around.Expression()))
	case shimast.KindParenthesizedExpression:
		return prover.typeOfTarget(around)
	case shimast.KindBinaryExpression:
		return prover.typeOfAssigned(around)
	case shimast.KindArrayLiteralExpression:
		position := literalShape(javaScriptString(positionText(slices.Index(around.Elements(), target))))

		return prover.partOfTarget(around, position)
	case shimast.KindShorthandPropertyAssignment, shimast.KindPropertyAssignment:
		name, known := prover.analyzer.propertyName(around.Name())
		if !known || around.Kind == shimast.KindShorthandPropertyAssignment &&
			around.AsShorthandPropertyAssignment().ObjectAssignmentInitializer != nil {
			return nil
		}

		return prover.partOfTarget(around.Parent, literalShape(javaScriptString(name)))
	default:
		return nil
	}
}

// typeOfAssigned is the type of what target = value gives to the target: in a pattern it is
// the default.
func (prover *prover) typeOfAssigned(assignment *shimast.Node) *shape {
	value := prover.valueType(assignment.AsBinaryExpression().Right)

	if !inAssignmentPattern(assignment) {
		return value
	}

	taken := prover.typeOfTarget(assignment)
	if taken == nil || value == nil {
		return nil
	}

	return prover.analyzer.unionOf([]*shape{taken, value})
}

// partOfTarget is the part of the value of a pattern that stands at a position or under a name.
func (prover *prover) partOfTarget(pattern *shimast.Node, key *shape) *shape {
	container := prover.typeOfTarget(pattern)
	if container == nil {
		return nil
	}

	part, known := prover.analyzer.valueAt(prover.analyzer.withoutMembers(container, isNullish), key)
	if !known {
		return nil
	}

	return part
}

// storesNewEmpty reports whether a value is a new empty list or collection, of which the
// other values of the variable say what it holds.
func (prover *prover) storesNewEmpty(declaration *shimast.Node, stored storedValue) bool {
	value := stored.expression
	if stored.isInitial && declaration.Kind == shimast.KindVariableDeclaration && declaration.Type() == nil {
		value = declaration.Initializer()
	}

	return value != nil && prover.analyzer.isNewEmpty(value)
}

// countOfValues is the number of all values of the variables that are being
// worked out. A type goes from one variable to the next in one round, so every
// type has arrived after so many rounds, unless it changes on the way.
func (prover *prover) countOfValues() int {
	count := settings.EmptyLength
	for _, declaration := range prover.variables.order {
		count += len(prover.valuesOf(declaration))
	}

	return count
}

// giveUp makes every variable that is being worked out one that is not known.
func (prover *prover) giveUp() {
	for _, known := range prover.variables.growing {
		known.unknown = true
	}
}

// valuesOf are the values that a variable gets, or none when they are not known.
func (prover *prover) valuesOf(declaration *shimast.Node) []storedValue {
	if startsEmpty(declaration) {
		return prover.elementsPut(declaration)
	}

	symbol := declaration.Symbol()
	if symbol == nil || len(symbol.Declarations()) > singleDeclaration {
		return nil
	}

	container := enclosingFunction(declaration)
	if container == nil {
		container = sourceFileOf(declaration).AsNode()
	}

	values, found := prover.variables.values[container]
	if !found {
		values = prover.assignedValues(container)
		prover.variables.values[container] = values
	}

	if hasInitialValue(declaration) {
		initial := storedValue{expression: nil, target: nil, isInitial: true, isElement: false}

		return append([]storedValue{initial}, values[symbol]...)
	}

	return values[symbol]
}

// hasInitialValue reports whether a declaration gives its variable a value: a
// pattern, an initializer and a loop over values do.
func hasInitialValue(declaration *shimast.Node) bool {
	if declaration.Kind == shimast.KindBindingElement || declaration.Initializer() != nil {
		return true
	}

	statement := declaration.Parent.Parent.Kind

	return statement == shimast.KindForOfStatement || statement == shimast.KindForInStatement
}

// assignedValues are the values that are assigned to each variable inside of a
// function or a file, also by the functions in it. An operator such as += makes
// no object.
func (prover *prover) assignedValues(container *shimast.Node) map[*shimast.Symbol][]storedValue {
	values := map[*shimast.Symbol][]storedValue{}

	var visit func(node *shimast.Node) bool

	visit = func(node *shimast.Node) bool {
		if mayStoreObject(node) {
			prover.addAssigned(values, node)
		}

		return node.ForEachChild(visit)
	}
	visit(container)

	return values
}

// addAssigned adds what an assignment or a loop stores in variables.
func (prover *prover) addAssigned(values map[*shimast.Symbol][]storedValue, assignment *shimast.Node) {
	assigned := assignedExpression(assignment)
	if assigned.Kind == shimast.KindVariableDeclarationList {
		return
	}

	forEachTarget(assigned, func(target *shimast.Node) {
		if target.Kind == shimast.KindIdentifier {
			stored := storedValue{expression: nil, target: target, isInitial: false, isElement: false}
			if assignment.Kind == shimast.KindBinaryExpression && skipOuter(assigned) == target {
				stored.expression = assignment.AsBinaryExpression().Right
			}

			symbol := prover.assignedSymbol(target)
			values[symbol] = append(values[symbol], stored)
		}
	})
}

// mayStoreObject reports whether an assignment can store an object: a loop and
// the operators =, ??=, ||= and &&= can.
func mayStoreObject(assignment *shimast.Node) bool {
	switch assignment.Kind {
	case shimast.KindBinaryExpression:
		switch assignment.AsBinaryExpression().OperatorToken.Kind {
		case shimast.KindEqualsToken, shimast.KindQuestionQuestionEqualsToken, shimast.KindBarBarEqualsToken,
			shimast.KindAmpersandAmpersandEqualsToken:
			return true
		default:
			return false
		}
	case shimast.KindForInStatement, shimast.KindForOfStatement:
		return true
	default:
		return false
	}
}
