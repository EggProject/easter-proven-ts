package analyze

import (
	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// argumentsName is the object with every argument of a function.
const argumentsName = "arguments"

// valueGroup are values of a function that can share an object: one can be
// the other, hold it or be a part of it. Two groups share no object.
type valueGroup struct {
	// joinedTo is the group this one became a part of, or nil.
	joinedTo *valueGroup
	// The fields from here to unknown belong to the one place the group was made
	// for, and are not joined. usedAfter is the first await after which the
	// function uses the place.
	usedAfter *shimast.Node
	// leaving and arriving are the ways its value leaves it and gets to it.
	leaving, arriving []valueFlow
	// keepers are the places that hold its value after the call.
	keepers []*keptPlace
	// givenBack and thrown mark the places of what the function returns and
	// throws, and unknown one whose value only the caller of a nested function
	// knows.
	givenBack, thrown, unknown bool

	// The fields from here on are joined.
	changed, held, later, returned, asserted, abandoned bool
	// outside is set when a value of it can come from outside the function.
	outside bool
	// given is set when a value of it is a parameter of a nested function: only
	// a call of that function shows what it is.
	given bool
	// handed is set when a value of it goes to a function the function read gets
	// as an argument.
	handed bool
	// entries is how many of the receiver and the parameters belong to it.
	entries int
}

func newValueGroup() *valueGroup {
	return &valueGroup{
		joinedTo: nil, entries: settings.EmptyLength, changed: false, held: false, later: false, returned: false,
		asserted: false, outside: false, given: false, handed: false, leaving: nil, arriving: nil, keepers: nil,
		givenBack: false, thrown: false, unknown: false, usedAfter: nil, abandoned: false,
	}
}

// root is the group a group is a part of now.
func (group *valueGroup) root() *valueGroup {
	for group.joinedTo != nil {
		if group.joinedTo.joinedTo != nil {
			group.joinedTo = group.joinedTo.joinedTo
		}

		group = group.joinedTo
	}

	return group
}

// joinGroups makes one group of all groups. nil is the group of a value that is
// no object.
func joinGroups(groups ...*valueGroup) *valueGroup {
	var joined *valueGroup

	for _, group := range groups {
		switch {
		case group == nil:
		case joined == nil:
			joined = group
		default:
			joined.root().take(group.root())
		}
	}

	return joined
}

// take makes another group a part of this one.
func (group *valueGroup) take(other *valueGroup) {
	if group == other {
		return
	}

	other.joinedTo = group
	group.entries += other.entries
	group.disturb(other.disturbance())
	group.returned = group.returned || other.returned
	group.outside = group.outside || other.outside
	group.given = group.given || other.given
	group.handed = group.handed || other.handed
}

// disturb records what a call can do to the values of a group.
func (group *valueGroup) disturb(value valueDisturbance) {
	if group == nil {
		return
	}

	group = group.root()
	group.changed = group.changed || value.changed
	group.held = group.held || value.held
	group.later = group.later || value.later
	group.abandoned = group.abandoned || value.abandoned
	group.asserted = group.asserted || value.asserted
}

func (group *valueGroup) disturbance() valueDisturbance {
	return valueDisturbance{
		changed: group.changed, held: group.held, later: group.later, returned: group.returned,
		asserted: group.asserted, linked: group.entries > singleArgument, abandoned: group.abandoned,
	}
}

// heldAlone reports whether only the function holds the values of a group:
// no code that runs outside its body can reach them.
func (group *valueGroup) heldAlone() bool {
	return !group.outside && !group.given && !group.held && !group.later && group.entries == settings.EmptyLength
}

// groupReader finds which values of a function can share an object, and
// what the function can do to them. It does not follow the order of the
// statements: whatever a place of the body can do holds for the whole body
// (a flow-insensitive analysis by unification, Steensgaard, "Points-to
// Analysis in Almost Linear Time", POPL 1996). Every form it does not know
// counts as code that can change and hold everything it gets.
type groupReader struct {
	analyzer *Analyzer
	// scope is the function read, or the file for the top level of a module.
	scope   *shimast.Node
	symbols map[*shimast.Symbol]*valueGroup
	values  map[*shimast.Node]*valueGroup
	// results are the groups of what nested functions return.
	results map[*shimast.Node]*valueGroup
	// callbacks are the nested functions whose arguments are known.
	callbacks map[*shimast.Node]bool
	// suspended are the nested functions at an await of which other code runs.
	suspended map[*shimast.Node]bool
	readers   map[shimast.Kind]func(node *shimast.Node)

	receiver *valueGroup
	further  *valueGroup
	outside  *valueGroup
	// thrown is the place of what the code read throws.
	thrown *valueGroup
	// catches are the catch clauses with a variable in the code read.
	catches []*shimast.Node
	// containers remembers objectsOf.
	containers map[*valueGroup][]*valueGroup
	// awaits are the awaits of the function read itself.
	awaits     []*shimast.Node
	parameters []*valueGroup
	nested     []*shimast.Node

	others bool
	gives  bool
	throws bool
	// rebinds is set when a variable declared outside the scope gets a value,
	// and closes when that is one of a function around it.
	rebinds bool
	closes  bool
	// yields is set when the caller runs in the middle of the body.
	yields bool
	// hands is set when the body runs a function it gets as an argument, and
	// reassigns when a parameter can stand for another value than the argument.
	hands     bool
	reassigns bool
}

// groupsOf reads a function, or the top level of a file.
func (analyzer *Analyzer) groupsOf(scope *shimast.Node) *groupReader {
	reader := &groupReader{
		analyzer: analyzer, scope: scope, symbols: map[*shimast.Symbol]*valueGroup{},
		values: map[*shimast.Node]*valueGroup{}, results: map[*shimast.Node]*valueGroup{},
		callbacks: map[*shimast.Node]bool{}, suspended: map[*shimast.Node]bool{}, nested: nil,
		receiver: newValueGroup(), parameters: nil, further: newValueGroup(), outside: newValueGroup(),
		readers: nil, others: false, gives: false, throws: false, rebinds: false,
		thrown: newValueGroup(), catches: nil, containers: map[*valueGroup][]*valueGroup{}, awaits: nil,
		closes: false, yields: false, hands: false, reassigns: false,
	}
	reader.outside.outside = true
	reader.thrown.thrown = true
	reader.readers = reader.formReaders()

	if isClass(scope) {
		reader.receiver.entries = singleArgument
		reader.readFields(scope)
		reader.finish()

		return reader
	}

	if !shimast.IsFunctionLike(scope) {
		reader.receiver.outside = true
		reader.read(scope)
		reader.finish()

		return reader
	}

	reader.receiver.entries, reader.further.entries = singleArgument, singleArgument
	reader.bindParameters()
	reader.readFunction()
	reader.finish()
	reader.usesAfterAwait(reader.awaits)

	return reader
}

// constructedClass is the class whose object the function read makes, or nil.
func (reader *groupReader) constructedClass() *shimast.Node {
	switch {
	case isClass(reader.scope):
		return reader.scope
	case reader.scope.Kind == shimast.KindConstructor:
		return reader.scope.Parent
	default:
		return nil
	}
}

func (reader *groupReader) readFunction() {
	scope := reader.scope

	if scope.Kind == shimast.KindConstructor {
		reader.readFields(scope.Parent)
	}

	for _, parameter := range scope.Parameters() {
		reader.read(parameter)
	}

	reader.read(scope.Body())

	if scope.Body().Kind != shimast.KindBlock {
		reader.returnedBy(scope, scope.Body())
	}

	if isGenerator(scope) {
		reader.heldByGenerator()
	}
}

// readFields reads the fields of a class, which its constructor writes.
func (reader *groupReader) readFields(class *shimast.Node) {
	for _, member := range class.Members() {
		if isInstanceField(member) {
			reader.read(member)
		}
	}
}

func isInstanceField(member *shimast.Node) bool {
	return member.Kind == shimast.KindPropertyDeclaration && !isStatic(member)
}

func (reader *groupReader) bindParameters() {
	for _, parameter := range argumentParameters(reader.scope) {
		group := reader.further
		if !isRest(parameter) {
			group = newValueGroup()
			group.entries = singleArgument
			reader.parameters = append(reader.parameters, group)
		}

		reader.bind(parameter.Name(), group)

		if isParameterProperty(parameter) {
			joinGroups(reader.receiver, group)
			reader.stored(group, reader.receiver, parameter)
		}
	}
}

// entered are the groups of the receiver and of every argument.
func (reader *groupReader) entered() []*valueGroup {
	return append([]*valueGroup{reader.receiver, reader.further}, reader.parameters...)
}

// heldByGenerator records that the body of a generator runs while the caller
// goes through the result.
func (reader *groupReader) heldByGenerator() {
	for _, group := range reader.entered() {
		group.root().returned = true
		group.root().held = true
		group.givenBack = true
	}
}

// finish draws the conclusions that need the whole body.
func (reader *groupReader) finish() {
	for _, function := range reader.nested {
		if !reader.callbacks[function] {
			reader.unknownArguments(function)
		}
	}

	reader.others = reader.others || reader.outside.root().changed
}

// unknownArguments records that the parameters of a nested function can get
// values that are not known.
func (reader *groupReader) unknownArguments(function *shimast.Node) {
	for _, parameter := range function.Parameters() {
		for _, name := range boundNames(parameter.Name()) {
			if group := reader.symbolGroup(reader.symbolOf(name)); group != nil {
				group.root().given = true
				group.unknown = true
			}
		}
	}
}

// disturbance is what a call of the function can do.
func (reader *groupReader) disturbance() disturbance {
	result := reader.seenDisturbance()
	result.others = result.others || result.closes || reader.hands

	entered := append([]*valueGroup{reader.receiver, reader.further}, reader.parameters...)
	for index, value := range append([]*valueDisturbance{&result.receiver, &result.further}, on(result.parameters)...) {
		handed := entered[index].root().handed
		value.held = value.held || handed
		// Whoever holds it can write it when other code runs.
		value.changed = value.changed || handed || value.held && (result.others || reader.yields)
	}

	reader.changesOwner(&result)

	return result
}

// byLibrary is what the function does when the standard library runs it. What
// a function does that it gets as an argument is left out, and a variable of a
// function around it is named apart: it shows only to who reaches that function.
func (reader *groupReader) byLibrary() disturbance {
	if reader.hands && reader.reassigns {
		return reader.disturbance()
	}

	return reader.seenDisturbance()
}

func (reader *groupReader) seenDisturbance() disturbance {
	result := disturbance{
		receiver: reader.disturbanceOf(reader.receiver), parameters: nil, further: reader.disturbanceOf(reader.further),
		others: reader.others || reader.rebinds, gives: reader.gives, throws: reader.throws, closes: reader.closes,
		hands: reader.hands,
	}
	for _, group := range reader.parameters {
		result.parameters = append(result.parameters, reader.disturbanceOf(group))
	}

	reader.changesOwner(&result)

	return result
}

// changesOwner records that a function written inside another one changes the
// object it belongs to when it changes something it did not get: that can be
// what it shares with the object, a variable or an object of the function
// around it.
func (reader *groupReader) changesOwner(result *disturbance) {
	result.receiver.changed = result.receiver.changed ||
		(result.others || result.closes) && outermostFunction(reader.scope.Parent) != nil
}

func on(values []valueDisturbance) []*valueDisturbance {
	places := make([]*valueDisturbance, len(values))
	for index := range values {
		places[index] = &values[index]
	}

	return places
}

func (reader *groupReader) disturbanceOf(group *valueGroup) valueDisturbance {
	group = group.root()
	value := group.disturbance()
	value.held = value.held || group.outside
	// Whoever holds it can write it when other code runs.
	value.changed = value.changed || value.held && (reader.others || reader.rebinds)

	return value
}

// unseen records that code runs that the analysis does not see, and that it
// gets the values of the groups.
func (reader *groupReader) unseen(groups ...*valueGroup) {
	reader.others, reader.throws = true, true

	for _, group := range groups {
		group.disturb(valueDisturbance{
			changed: true, held: true, later: false, returned: false, asserted: false, linked: false,
			abandoned: false,
		})
	}
}

func (group *valueGroup) hold() {
	group.disturb(valueDisturbance{
		changed: false, held: true, later: false, returned: false, asserted: false, linked: false,
		abandoned: false,
	})
}

func (group *valueGroup) change() {
	group.disturb(valueDisturbance{
		changed: true, held: false, later: false, returned: false, asserted: false, linked: false,
		abandoned: false,
	})
}

// inScope reports whether a node is written inside the function read.
func (reader *groupReader) inScope(node *shimast.Node) bool { return within(node, reader.scope) }

func (reader *groupReader) symbolOf(identifier *shimast.Node) *shimast.Symbol {
	return reader.analyzer.valueSymbol(identifier)
}

// valueSymbol is the variable, parameter or function an identifier names;
// the name of a shorthand property names one, too, and not the property.
// TypeScript looks for the name in one scope after the other on every question,
// and every rule asks for the same names again.
func (analyzer *Analyzer) valueSymbol(identifier *shimast.Node) *shimast.Symbol {
	if known, found := analyzer.symbols[identifier]; found {
		return known
	}

	analyzer.symbols[identifier] = analyzer.resolvedSymbol(identifier)

	return analyzer.symbols[identifier]
}

func (analyzer *Analyzer) resolvedSymbol(identifier *shimast.Node) *shimast.Symbol {
	if parent := identifier.Parent; parent != nil && parent.Kind == shimast.KindShorthandPropertyAssignment &&
		parent.Name() == identifier {
		return analyzer.withoutAlias(analyzer.checker.GetShorthandAssignmentValueSymbol(parent))
	}

	return analyzer.withoutAlias(analyzer.checker.GetSymbolAtLocation(identifier))
}

// symbolGroup is the group of the value a name stands for.
func (reader *groupReader) symbolGroup(symbol *shimast.Symbol) *valueGroup {
	if known, found := reader.symbols[symbol]; found {
		return known
	}

	if symbol == nil || symbol.ValueDeclaration() == nil || !reader.inScope(symbol.ValueDeclaration()) {
		return reader.outside
	}

	group := newValueGroup()
	reader.symbols[symbol] = group

	switch declaration := symbol.ValueDeclaration(); {
	case declaration.Kind == shimast.KindFunctionDeclaration, isClass(declaration):
		reader.joinCaptured(group, declaration)
	case declaration.Kind == shimast.KindVariableDeclaration && reader.analyzer.functionInConstant(declaration) != nil:
		reader.joinCaptured(group, declaration.Initializer())
	default:
	}

	return group
}

// joinCaptured joins the values a nested function or class can use to the
// group of the function: whoever has the function reaches them.
func (reader *groupReader) joinCaptured(group *valueGroup, function *shimast.Node) {
	var join func(node *shimast.Node) bool

	join = func(node *shimast.Node) bool {
		if isTypeNode(node) {
			return false
		}

		captured := reader.capturedGroup(node, function)
		joinGroups(group, captured)
		reader.captured(captured, group, function)
		node.ForEachChild(join)

		return false
	}

	function.ForEachChild(join)
}

// capturedGroup is the group of a value that a name inside a nested function
// reaches outside of it, or nil.
func (reader *groupReader) capturedGroup(node, function *shimast.Node) *valueGroup {
	switch {
	case node.Kind == shimast.KindThisKeyword, node.Kind == shimast.KindSuperKeyword:
		return reader.thisGroup(node)
	case node.Kind != shimast.KindIdentifier || isDeclarationName(node):
		return nil
	default:
	}

	symbol := reader.symbolOf(node)
	if symbol == nil || symbol.ValueDeclaration() == nil || !reader.inScope(symbol.ValueDeclaration()) ||
		within(symbol.ValueDeclaration(), function) || !reader.analyzer.isReference(node) {
		return nil
	}

	return reader.symbolGroup(symbol)
}

func within(node, around *shimast.Node) bool {
	for current := node; current != nil; current = current.Parent {
		if current == around {
			return true
		}
	}

	return false
}

// thisGroup is the group of this and super.
func (reader *groupReader) thisGroup(node *shimast.Node) *valueGroup {
	owner := thisOwner(node)
	if owner == reader.scope || owner != nil && isInstanceField(owner) && owner.Parent == reader.constructedClass() {
		return reader.receiver
	}

	return reader.outside
}

// boundNames are the identifiers a name or a pattern declares.
func boundNames(name *shimast.Node) []*shimast.Node {
	if name.Kind == shimast.KindIdentifier {
		return []*shimast.Node{name}
	}

	var names []*shimast.Node

	for _, element := range name.Elements() {
		if element.Name() != nil {
			names = append(names, boundNames(element.Name())...)
		}
	}

	return names
}

// bindOne gives one variable of a name or a pattern its part of the value.
func (reader *groupReader) bindOne(name, identifier *shimast.Node, group *valueGroup) {
	bound := reader.symbolGroup(reader.symbolOf(identifier))
	joinGroups(bound, group)

	if name == identifier {
		reader.copied(group, bound)
	} else {
		reader.readFrom(group, bound, identifier)
	}
}

// bind gives the variables of a name or a pattern a value of a group.
func (reader *groupReader) bind(name *shimast.Node, group *valueGroup) {
	for _, identifier := range boundNames(name) {
		if reader.analyzer.isReference(identifier) {
			reader.bindOne(name, identifier, group)
		}
	}

	if name.Kind == shimast.KindIdentifier {
		return
	}

	reader.implicitly(group, reader.analyzer.patternMembers(name))

	if reader.analyzer.patternRuns(name) {
		reader.unseen(group)
	}
}

// groupOf is the group of the value of an expression, or nil when it is no
// object.
func (reader *groupReader) groupOf(node *shimast.Node) *valueGroup {
	if node == nil {
		return nil
	}

	for node.Kind == shimast.KindParenthesizedExpression {
		node = node.Expression()
	}

	if assertedType(node) != nil {
		return reader.assertedGroup(node)
	}

	if known, found := reader.values[node]; found {
		return known
	}

	if !reader.analyzer.hidesObject(node) && !reader.analyzer.isReference(node) {
		return nil
	}

	return reader.addGroupOf(node)
}

func (reader *groupReader) addGroupOf(node *shimast.Node) *valueGroup {
	group := reader.newGroupOf(node)
	reader.values[node] = group

	if reader.analyzer.hidesObject(node) || reader.analyzer.hidesType(node) {
		joinGroups(reader.outside, group)
		reader.losesSight(node, group)
	}

	return group
}

// hidesType reports whether the type of an expression does not say what its
// value is. An object can go on from there under the type of a number, without
// an assertion for any and through a type guard for unknown, and come back
// from it. The analysis does not follow a number, so a value of such a type
// can be every value that went that way: all of them count as values from
// outside the function.
func (analyzer *Analyzer) hidesType(node *shimast.Node) bool {
	current := analyzer.checker.GetTypeAtLocation(node)

	return current == nil || current.Flags()&shimchecker.TypeFlagsAnyOrUnknown != noFlags
}

// assertedGroup is the group of value as Type. A type that hides that the
// value is an object ends what the analysis can follow, and a type that makes
// an object of another value starts with a value nobody knows.
func (reader *groupReader) assertedGroup(node *shimast.Node) *valueGroup {
	group := reader.groupOf(node.Expression())

	if !reader.analyzer.isReference(node) {
		if group != nil && reader.analyzer.isReference(node.Expression()) {
			reader.unseen(group)
			group.lost(reader.unproven(node))
		}

		return nil
	}

	if group == nil {
		return reader.outside
	}

	group.root().asserted = true

	if reader.analyzer.hidesType(node) {
		joinGroups(reader.outside, group)
	}

	return group
}

func (reader *groupReader) newGroupOf(node *shimast.Node) *valueGroup {
	switch node.Kind {
	case shimast.KindIdentifier:
		return reader.identifierGroup(node)
	case shimast.KindThisKeyword, shimast.KindSuperKeyword:
		return reader.thisGroup(node)
	case shimast.KindPropertyAccessExpression, shimast.KindElementAccessExpression:
		return reader.partGroup(node)
	case shimast.KindNonNullExpression, shimast.KindSatisfiesExpression, shimast.KindAwaitExpression,
		shimast.KindAsExpression, shimast.KindTypeAssertionExpression:
		// An assertion comes here only as const, which gives no other type.
		return reader.groupOf(node.Expression())
	case shimast.KindConditionalExpression:
		conditional := node.AsConditionalExpression()

		return reader.either(reader.groupOf(conditional.WhenTrue), reader.groupOf(conditional.WhenFalse))
	case shimast.KindBinaryExpression:
		return reader.binaryGroup(node.AsBinaryExpression())
	case shimast.KindCallExpression, shimast.KindNewExpression, shimast.KindTaggedTemplateExpression:
		return reader.resultOf(node)
	default:
		return reader.madeGroup(node)
	}
}

// madeGroup is the group of an expression that makes a new object.
func (reader *groupReader) madeGroup(node *shimast.Node) *valueGroup {
	switch node.Kind {
	case shimast.KindArrayLiteralExpression, shimast.KindObjectLiteralExpression:
		return reader.literalGroup(node)
	case shimast.KindArrowFunction, shimast.KindFunctionExpression, shimast.KindClassExpression:
		group := newValueGroup()
		reader.joinCaptured(group, node)

		return group
	case shimast.KindRegularExpressionLiteral:
		return newValueGroup()
	default:
		return reader.outside
	}
}

func (reader *groupReader) identifierGroup(node *shimast.Node) *valueGroup {
	if node.Text() == argumentsName {
		arguments := newValueGroup()
		for _, group := range append([]*valueGroup{reader.further}, reader.parameters...) {
			joinGroups(arguments, group)
			reader.stored(group, arguments, node)
		}

		return arguments
	}

	return reader.symbolGroup(reader.symbolOf(node))
}

// partGroup is the group of a field or an element: that of the object it is
// read from. A part of a value that is no object is new.
func (reader *groupReader) partGroup(node *shimast.Node) *valueGroup {
	group := reader.groupOf(node.Expression())
	part := newValueGroup()
	joinGroups(part, group)
	reader.readFrom(group, part, node)

	return part
}

func (reader *groupReader) binaryGroup(expression *shimast.BinaryExpression) *valueGroup {
	switch operator := expression.OperatorToken.Kind; {
	case givesRight(operator):
		return reader.either(reader.groupOf(expression.Right))
	case givesEither(operator):
		return reader.either(reader.groupOf(expression.Left), reader.groupOf(expression.Right))
	default:
		return reader.outside
	}
}

// literalGroup is the group of an array or object literal: it is new, and
// holds the values written in it.
func (reader *groupReader) literalGroup(node *shimast.Node) *valueGroup {
	group := newValueGroup()

	var parts []*shimast.Node
	if node.Kind == shimast.KindObjectLiteralExpression {
		parts = node.Properties()
	} else {
		parts = node.Elements()
	}

	hold := func(value *shimast.Node) {
		held := reader.groupOf(value)
		joinGroups(group, held)
		reader.stored(held, group, value)
	}

	for index, part := range parts {
		switch part.Kind {
		case shimast.KindOmittedExpression:
		case shimast.KindPropertyAssignment:
			hold(part.Initializer())
		case shimast.KindShorthandPropertyAssignment:
			hold(part.Name())
		case shimast.KindSpreadAssignment, shimast.KindSpreadElement:
			reader.spreadIn(group, part, parts[index+singleArgument:])
		case shimast.KindMethodDeclaration, shimast.KindGetAccessor, shimast.KindSetAccessor:
			reader.joinCaptured(group, part)
		default:
			hold(part)
		}
	}

	return group
}

// spreadIn puts the parts of a spread value into a literal, without those that
// the properties after it replace.
func (reader *groupReader) spreadIn(group *valueGroup, spread *shimast.Node, after []*shimast.Node) {
	if reader.analyzer.holdsReferences(spread.Expression()) {
		held := reader.groupOf(spread.Expression())
		joinGroups(group, held)

		if reader.analyzer.leavesParts(spread, after) {
			reader.stored(held, group, spread)
		} else {
			// The functions among the parts hold what they captured.
			functions := newValueGroup()
			reader.flow(held, functions, functionFlow, nil)
			reader.stored(functions, group, spread)
		}
	}
}
