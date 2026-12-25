package analyze

import (
	"cmp"
	"maps"
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/diagnostic"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// holderKind is who holds a value a function uses: the function itself (a
// variable it declares, or a parameter, also this in a method, which its
// caller hands over: whether the caller loses the value is decided from what
// the body does with it), the constructor that makes it (this in a
// constructor), the code around the function (a variable declared outside
// it), the function as a holder of what it captured from the function it is
// written in when that function can return before it runs, or nobody the
// analysis knows (this outside a method, a parameter of a nested function in
// a summary).
type holderKind int

const (
	holderLocal holderKind = iota
	holderParameter
	holderConstructed
	holderOuter
	holderCaptured
	holderUnknown
)

// receiverPosition is the position of this among the parameters.
const receiverPosition = -1

// holder is a binding a value can belong to. A local binding's value can
// belong to several holders: const alias = item belongs to alias and to item.
type holder struct {
	symbol *shimast.Symbol
	// declared is the type through which the binding is written (bindingType), or
	// nil when it is not known.
	declared *shape
	name     string
	// iterated are the holders of what a for...of loop goes through when the
	// binding is its variable.
	iterated []*holder
	kind     holderKind
	// position is which argument of the call a parameter holds, or
	// receiverPosition.
	position int
	// mutable marks a value whose declared type can be an object or an array
	// that code can change: its type is a condition the prover relies on, so a
	// second holder of it could break it.
	mutable bool
}

// owned reports whether the function may move, store or return the value of
// the holder.
func (current *holder) owned() bool {
	return current.kind == holderLocal || current.kind == holderParameter
}

// reason says why the function does not own the value of a holder.
func (current *holder) reason() string {
	switch current.kind {
	case holderConstructed:
		return current.name + " is the object the constructor makes, and the caller of the constructor gets it"
	case holderOuter:
		return current.name + " is declared outside this function"
	case holderCaptured:
		return current.name + " is captured from the function this function is written in, " +
			"and this function can run more than once"
	default:
		return current.name + " is not owned by this function"
	}
}

// moveRecord is where a holder's value was moved, for messages. stores says
// where the function it was moved into stores it, or is "" for a value stored
// where it was moved. later marks a move into a function that can run after
// the function walked returns: that function still holds the value, so a
// later use is a second holder.
type moveRecord struct {
	at *shimast.Node
	// declared is the type of the place the value went to, or nil when it is not
	// known.
	declared *shape
	// element is the variable of a loop when the value was moved through it to a
	// place that keeps its conditions: an iteration gives away its own element,
	// and the next one gets another. An array can hold one object twice, so a
	// place that can break a condition takes the whole array.
	element  *holder
	into     string
	location string
	stores   string
	later    bool
}

// takesMore reports whether a record takes more than known, the record of the
// same holder on another path that took only an element of a loop.
func (record *moveRecord) takesMore(known *moveRecord) bool {
	return known.element != nil && record.element == nil
}

// ownershipState is what the walk knows at one point of a function: the
// holders of each local binding, the holders whose value was moved, the
// holders a nested function that can run later captured, and the first
// await on a path to this point.
type ownershipState struct {
	holders  map[*shimast.Symbol][]*holder
	moved    map[*holder]moveRecord
	captured map[*holder]*shimast.Node
	// awaited is the first await on a path to this point, or nil: the code
	// from here on can run after the function returned its promise.
	awaited *shimast.Node
}

func newOwnershipState() *ownershipState {
	return &ownershipState{
		holders:  map[*shimast.Symbol][]*holder{},
		moved:    map[*holder]moveRecord{},
		captured: map[*holder]*shimast.Node{},
		awaited:  nil,
	}
}

func (state *ownershipState) copied() *ownershipState {
	copied := newOwnershipState()
	for symbol, holders := range state.holders {
		copied.holders[symbol] = slices.Clone(holders)
	}

	maps.Copy(copied.moved, state.moved)
	maps.Copy(copied.captured, state.captured)
	copied.awaited = state.awaited

	return copied
}

// mergedWith joins the states of two paths: a binding belongs to the holders
// of both, a holder moved or captured on one path is moved or captured, and
// an await on one path has happened.
func (state *ownershipState) mergedWith(other *ownershipState) *ownershipState {
	merged := state.copied()
	merged.awaited = cmp.Or(state.awaited, other.awaited)

	for symbol, holders := range other.holders {
		merged.holders[symbol] = unionOfHolders(merged.holders[symbol], holders)
	}

	merged.addMoved(other.moved)

	for current, node := range other.captured {
		if _, found := merged.captured[current]; !found {
			merged.captured[current] = node
		}
	}

	return merged
}

// addMoved adds what was moved on another path.
func (state *ownershipState) addMoved(moved map[*holder]moveRecord) {
	for current, record := range moved {
		known, found := state.moved[current]
		if !found || record.takesMore(&known) {
			state.moved[current] = record
		}
	}
}

// size counts what a state records: a state merged from this one records the
// same exactly when it has the same size.
func (state *ownershipState) size() int {
	size := len(state.moved) + len(state.captured)
	for _, holders := range state.holders {
		size += len(holders)
	}

	for _, record := range state.moved {
		if record.element == nil {
			size++
		}
	}

	if state.awaited != nil {
		size++
	}

	return size
}

// unionOfHolders appends the holders of added that holders lacks, in order.
func unionOfHolders(holders, added []*holder) []*holder {
	result := slices.Clone(holders)
	for _, current := range added {
		if !slices.Contains(result, current) {
			result = append(result, current)
		}
	}

	return result
}

// sharesHolder reports whether two lists of holders have one in common.
func sharesHolder(first, second []*holder) bool {
	return slices.ContainsFunc(first, func(current *holder) bool { return slices.Contains(second, current) })
}

// ownershipWalker walks one function (or the top level of a module) in
// execution order and applies the ownership rules: a value given to a function
// that stores it cannot be used afterwards (CP401); only a value the function
// owns can be given away (CP402); a mutable value must not get a second
// holder: a variable declared outside the function stored in another place or
// returned, or a value lent together with a part of it to one call (CP403); a
// function that can run after the call returns holds the mutable values it
// captures, so a value used after such a capture has two holders (CP403). In
// summary mode it reports nothing and records what the function does with
// its parameters.
type ownershipWalker struct {
	analyzer *Analyzer
	file     *shimast.SourceFile
	// function is the function walked, or nil for the top level of a module.
	function *shimast.Node
	state    *ownershipState
	// summary gets the effects of the function, or is nil when the rules are
	// applied and reported.
	summary  *functionEffects
	holders  map[*shimast.Symbol]*holder
	receiver *holder
	reported map[*shimast.Node]bool
	// found gets the places the rules report, in place of a report, or is nil.
	found           map[*shimast.Node]bool
	statementKinds  map[shimast.Kind]func(statement *shimast.Node) bool
	expressionKinds map[shimast.Kind]func(expression *shimast.Node)
	holderKinds     map[shimast.Kind]func(expression *shimast.Node) []*holder
	name            string
	// leaving are the paths that left the code walked early, and collecting is
	// how many statements and functions around it need to know them.
	leaving    leavingPaths
	collecting int
	// nesting is how many nested functions around the code walked belong to
	// the function summarized.
	nesting int
	// receiverTyped is set once whether the value of this can change is known.
	receiverTyped bool
}

func (analyzer *Analyzer) newOwnershipWalker(file *shimast.SourceFile, function *shimast.Node) *ownershipWalker {
	name := moduleTopLevel
	if function != nil {
		name = functionName(function)
	}

	walker := &ownershipWalker{
		analyzer: analyzer, file: file, function: function, state: newOwnershipState(), summary: nil,
		holders:  map[*shimast.Symbol]*holder{},
		reported: map[*shimast.Node]bool{}, name: name, receiverTyped: false,
		found: nil, nesting: settings.EmptyLength, receiver: nil,
		leaving: leavingPaths{exits: nil, jumps: nil}, collecting: settings.EmptyLength,
		statementKinds: nil, expressionKinds: nil, holderKinds: nil,
	}
	walker.receiver = walker.receiverHolder()
	walker.statementKinds = walker.statementWalkers()
	walker.expressionKinds = walker.expressionWalkers()
	walker.holderKinds = walker.holderReaders()

	return walker
}

// checkOwnership applies the ownership rules to a function.
func (analyzer *Analyzer) checkOwnership(file *shimast.SourceFile, function *shimast.Node) {
	if !analyzer.ownership || function.Body() == nil {
		return
	}

	analyzer.newOwnershipWalker(file, function).walkFunction(function)
}

// checkModuleOwnership applies the ownership rules to the top level of a
// module, whose variables it owns.
func (analyzer *Analyzer) checkModuleOwnership(file *shimast.SourceFile) {
	if !analyzer.ownership {
		return
	}

	analyzer.newOwnershipWalker(file, nil).statements(file.Statements.Nodes)
}

// placesReported are the places in a function, or in the top level of a module
// when it is nil, that the ownership rules report.
func (analyzer *Analyzer) placesReported(file *shimast.SourceFile, function *shimast.Node) map[*shimast.Node]bool {
	scope := function
	if scope == nil {
		scope = file.AsNode()
	}

	if known, found := analyzer.reportedPlaces[scope]; found {
		return known
	}

	walker := analyzer.newOwnershipWalker(file, function)
	walker.found = map[*shimast.Node]bool{}
	analyzer.reportedPlaces[scope] = walker.found

	if function == nil {
		walker.statements(file.Statements.Nodes)
	} else {
		walker.walkFunction(function)
	}

	return walker.found
}

// walkFunction binds the parameters and walks the body; an expression body
// is returned.
func (walker *ownershipWalker) walkFunction(function *shimast.Node) {
	walker.walkBody(function)

	if body := function.Body(); body.Kind != shimast.KindBlock {
		walker.returned(body)
	}
}

// walkBody binds the parameters of a function and walks its body.
func (walker *ownershipWalker) walkBody(function *shimast.Node) {
	walker.bindArguments(function, nil)
	walker.keepsProperties(function)
	walker.walkStatements(function.Body())
}

// keepsProperties records in a summary that a constructor stores the arguments
// of its parameter properties in the new object.
func (walker *ownershipWalker) keepsProperties(function *shimast.Node) {
	for _, parameter := range argumentParameters(function) {
		if isParameterProperty(parameter) {
			walker.keep(walker.symbolHolders(walker.symbolOf(parameter.Name())), walker.placeOf(parameter),
				walker.analyzer.shapeOf(parameter.Type()))
		}
	}
}

// isParameterProperty reports whether a parameter of a constructor declares a
// field, too.
func isParameterProperty(parameter *shimast.Node) bool {
	return parameter.ModifierFlags()&shimast.ModifierFlagsParameterPropertyModifier != noFlags
}

// bindArguments binds the parameters of a function to the holders of its
// arguments and of its default values.
func (walker *ownershipWalker) bindArguments(function *shimast.Node, from []*holder) {
	for _, parameter := range argumentParameters(function) {
		walker.bindTo(parameter.Name(), walker.withDefault(from, parameter.Initializer()))
	}
}

// withDefault walks a default value, which runs or not, and adds its holders
// to those of the value it stands in for.
func (walker *ownershipWalker) withDefault(from []*holder, standard *shimast.Node) []*holder {
	if standard == nil {
		return from
	}

	before := walker.state.copied()
	walker.expression(standard)
	walker.state = before.mergedWith(walker.state)

	return unionOfHolders(from, walker.holdersOf(standard))
}

// walkStatements walks the body of a function: a block or an expression.
func (walker *ownershipWalker) walkStatements(body *shimast.Node) {
	if body.Kind == shimast.KindBlock {
		walker.statements(body.AsBlock().Statements.Nodes)
	} else {
		walker.expression(body)
	}
}

// enclosingFunction is the function whose code a node is, or nil at the top
// level of a module.
func enclosingFunction(node *shimast.Node) *shimast.Node {
	for current := node.Parent; current != nil; current = current.Parent {
		if shimast.IsFunctionLike(current) && current.Body() != nil ||
			current.Kind == shimast.KindClassStaticBlockDeclaration || current.Kind == shimast.KindPropertyDeclaration {
			return current
		}
	}

	return nil
}

// inside reports whether node is inside container.
func inside(node, container *shimast.Node) bool {
	for current := node; current != nil; current = current.Parent {
		if current == container {
			return true
		}
	}

	return false
}

// holderOf is the holder a binding stands for, or nil for a symbol that is
// not a variable or a parameter of the project. A variable of the standard
// library or of a package (document, window) belongs to code the plugin does
// not analyse, like the values such code returns.
func (walker *ownershipWalker) holderOf(symbol *shimast.Symbol) *holder {
	symbol = walker.analyzer.withoutAlias(symbol)
	if symbol == nil || symbol.ValueDeclaration() == nil {
		return nil
	}

	if known, found := walker.holders[symbol]; found {
		return known
	}

	declaration := symbol.ValueDeclaration()
	if !walker.analyzer.isProjectFile(sourceFileOf(declaration)) {
		return nil
	}

	var created *holder

	switch declaration.Kind {
	case shimast.KindParameter:
		created = walker.parameterHolder(symbol, declaration)
	case shimast.KindVariableDeclaration, shimast.KindBindingElement:
		created = walker.variableHolder(symbol, declaration)
	default:
		return nil
	}

	walker.holders[symbol] = created

	return created
}

func (walker *ownershipWalker) parameterHolder(symbol *shimast.Symbol, declaration *shimast.Node) *holder {
	created := walker.newHolder(symbol, declaration)
	walker.placeParameter(created, declaration)

	return created
}

func (walker *ownershipWalker) newHolder(symbol *shimast.Symbol, declaration *shimast.Node) *holder {
	created := &holder{
		symbol: symbol, declared: nil, name: symbol.Name(), kind: holderOuter, position: receiverPosition,
		iterated: nil, mutable: walker.analyzer.mutableDeclaration(declaration),
	}

	created.declared = walker.analyzer.bindingType(symbol)

	return created
}

// placeParameter records who holds the value of a parameter, and which
// argument it is: the function walked when it is a parameter of it or was captured by a
// move, nobody the analysis knows for a parameter of a nested function, the
// code around the function otherwise.
func (walker *ownershipWalker) placeParameter(created *holder, declaration *shimast.Node) {
	owner := enclosingFunction(declaration)

	switch {
	case walker.function != nil && owner == walker.function:
		created.kind = holderParameter
		created.position = slices.Index(argumentParameters(owner), declaration)
	case walker.function == nil || inside(declaration, walker.function):
		created.kind = holderUnknown
	case walker.capturedByMove(owner):
		created.kind = holderCaptured
	default:
		created.kind = holderOuter
	}
}

// parameterAround is the parameter whose pattern declares a name, or nil:
// the item of ({ item }: Order) is a part of the argument.
func parameterAround(declaration *shimast.Node) *shimast.Node {
	for current := declaration; current != nil; current = current.Parent {
		switch current.Kind {
		case shimast.KindParameter:
			return current
		case shimast.KindBindingElement, shimast.KindObjectBindingPattern, shimast.KindArrayBindingPattern:
		default:
			return nil
		}
	}

	return nil
}

func (walker *ownershipWalker) variableHolder(symbol *shimast.Symbol, declaration *shimast.Node) *holder {
	created := walker.newHolder(symbol, declaration)

	if parameter := parameterAround(declaration); parameter != nil {
		walker.placeParameter(created, parameter)

		return created
	}

	switch owner := enclosingFunction(declaration); {
	case walker.function == nil && owner == nil && sourceFileOf(declaration) == walker.file,
		walker.function != nil && inside(declaration, walker.function):
		created.kind = holderLocal
	case walker.capturedByMove(owner):
		created.kind = holderCaptured
	default:
	}

	return created
}

// capturedByMove reports whether the function walked holds a value it
// captured from owner, the function it is written in, which owns the value:
// the function walked can run after owner returns, so the capture moved the
// value into it.
func (walker *ownershipWalker) capturedByMove(owner *shimast.Node) bool {
	return owner != nil && walker.function != nil && enclosingFunction(walker.function) == owner &&
		walker.analyzer.newOwnershipWalker(walker.file, owner).holdsLater(walker.function)
}

// receiverHolder is the holder of this in the function walked. In a method,
// an accessor and a function that declares a this parameter, this is an
// implicit parameter; in a constructor it is the new object. Anywhere else (an
// arrow function, which uses the this of the function it is written in, the
// module top level) nobody the analysis knows holds it. Without a declared
// this parameter, whether the value can change is decided from the type of the
// first this (receiverHolders).
func (walker *ownershipWalker) receiverHolder() *holder {
	receiver := &holder{
		symbol: nil, declared: nil, name: thisKeyword, kind: holderUnknown, position: receiverPosition, mutable: false,
		iterated: nil,
	}
	if walker.function == nil {
		return receiver
	}

	if parameter := thisParameterOf(walker.function); parameter != nil {
		receiver.kind = holderParameter
		receiver.declared = walker.analyzer.shapeOf(parameter.Type())
		receiver.mutable = walker.analyzer.mutableShape(receiver.declared)
		walker.receiverTyped = true

		return receiver
	}

	switch walker.function.Kind {
	case shimast.KindMethodDeclaration, shimast.KindGetAccessor, shimast.KindSetAccessor:
		receiver.kind = holderParameter
	case shimast.KindConstructor:
		receiver.kind = holderConstructed
	default:
	}

	return receiver
}

// thisKeyword names this in messages.
const thisKeyword = "this"

// thisParameterOf is the this parameter a function declares, or nil.
func thisParameterOf(function *shimast.Node) *shimast.Node {
	parameters := function.Parameters()
	if len(parameters) > settings.EmptyLength && isThisParameter(parameters[settings.FirstElement]) {
		return parameters[settings.FirstElement]
	}

	return nil
}

// argumentParameters are the parameters of a function that get its
// arguments: all of them but a this parameter.
func argumentParameters(function *shimast.Node) []*shimast.Node {
	parameters := function.Parameters()
	if thisParameterOf(function) != nil {
		return parameters[singleArgument:]
	}

	return parameters
}

// mutableDeclaration reports whether the value of a variable or a parameter
// can be an object or an array that code can change: by its declared type,
// or by its TypeScript type when it declares none. The value of a type
// declared outside the project belongs to code outside it (foreignType).
func (analyzer *Analyzer) mutableDeclaration(declaration *shimast.Node) bool {
	if analyzer.foreignType(analyzer.checker.GetTypeAtLocation(declaration.Name())) {
		return false
	}

	if typeNode := declaration.Type(); typeNode != nil {
		return analyzer.mutableShape(analyzer.shapeOf(typeNode))
	}

	return analyzer.mutableType(analyzer.checker.GetTypeAtLocation(declaration.Name()))
}

// mutableShape reports whether a value of a declared type can be an object
// or an array that code can change: anything but a number, a string, a
// boolean, a literal, a function and a deeply readonly object or array. A
// type the plugin does not resolve (a type parameter, a type declared
// outside the project, unknown) can be such an object.
func (analyzer *Analyzer) mutableShape(declared *shape) bool {
	switch declared.kind {
	case shapeScalar, shapeLiteral, shapeTypeof, shapeFunction:
		return false
	default:
		return !analyzer.deeplyReadonly(declared, map[*shape]bool{})
	}
}

// mutableType reports whether a value of a TypeScript type can be an object
// or an array other than a function or a class.
func (analyzer *Analyzer) mutableType(current *shimchecker.Type) bool {
	switch {
	case current == nil:
		return true
	case current.Flags()&shimchecker.TypeFlagsUnionOrIntersection != noFlags:
		return slices.ContainsFunc(current.Types(), analyzer.mutableType)
	case current.Flags()&referenceFlags == noFlags:
		return false
	default:
		return len(shimchecker.Checker_getSignaturesOfType(analyzer.checker, current, shimchecker.SignatureKindCall)) ==
			settings.EmptyLength && len(shimchecker.Checker_getSignaturesOfType(
			analyzer.checker, current, shimchecker.SignatureKindConstruct)) == settings.EmptyLength
	}
}

// isLocal reports whether a symbol is a binding of the function walked.
func (walker *ownershipWalker) isLocal(symbol *shimast.Symbol) bool {
	_, found := walker.state.holders[symbol]

	return found
}

// bindTo binds every name of a declaration name or pattern to its own holder
// and the holders of the value it is read from.
func (walker *ownershipWalker) bindTo(name *shimast.Node, from []*holder) {
	if name == nil {
		return
	}

	if name.Kind == shimast.KindIdentifier {
		walker.bindName(name, from)

		return
	}

	walker.destructured(name)

	name.ForEachChild(func(child *shimast.Node) bool {
		if child.Kind == shimast.KindBindingElement {
			walker.bindElement(child, from)
		} else if !isTypeNode(child) {
			walker.bindTo(child, from)
		}

		return false
	})
}

// bindElement binds one part of a pattern, whose key and default value are
// expressions.
func (walker *ownershipWalker) bindElement(element *shimast.Node, from []*holder) {
	if key := element.PropertyName(); key != nil && key.Kind == shimast.KindComputedPropertyName {
		walker.expression(key.Expression())
	}

	walker.bindTo(element.Name(), walker.withDefault(from, element.Initializer()))
}

// bindName binds one identifier: its value is new, apart from what it is
// read from.
func (walker *ownershipWalker) bindName(name *shimast.Node, from []*holder) {
	symbol := walker.symbolOf(name)
	if own := walker.holderOf(symbol); own != nil {
		if _, rebound := walker.state.holders[symbol]; rebound {
			// What ran before can have thrown, and the catch clause sees the old value.
			walker.exit()
		}

		walker.state.holders[symbol] = unionOfHolders([]*holder{own}, from)
		delete(walker.state.moved, own)
	}
}

func (walker *ownershipWalker) symbolOf(identifier *shimast.Node) *shimast.Symbol {
	return walker.analyzer.valueSymbol(identifier)
}

// report reports an ownership diagnostic, except in a summary.
func (walker *ownershipWalker) report(node *shimast.Node, code diagnostic.Code, headline, suggestion string) {
	if walker.summary != nil {
		return
	}

	if walker.found != nil {
		walker.found[node] = true

		return
	}

	report := diagnostic.OwnershipReport{
		Code:       code,
		Headline:   headline,
		Location:   walker.analyzer.location(walker.file, node),
		Function:   walker.name,
		Suggestion: suggestion,
	}
	walker.analyzer.report(walker.file, node, code, report.Format())
}

// used checks a read of a binding: its value must not have been moved.
func (walker *ownershipWalker) used(identifier *shimast.Node, symbol *shimast.Symbol) {
	walker.usedHolders(identifier, walker.state.holders[symbol])
}

// usedHolders checks a read of a value that belongs to holders: none of them
// may have been moved.
func (walker *ownershipWalker) usedHolders(identifier *shimast.Node, holders []*holder) {
	if walker.summary != nil {
		walker.usedAfterAwait(holders)

		return
	}

	if walker.reported[identifier] {
		return
	}

	for _, current := range holders {
		if record, moved := walker.state.moved[current]; moved && !slices.Contains(holders, record.element) {
			walker.reportUseAfterMove(identifier, &record)

			return
		}
	}
}

// usedAfterAwait records in a summary that the function still uses an
// argument after an await: that part runs after the function returned its
// promise, when the caller runs again.
func (walker *ownershipWalker) usedAfterAwait(holders []*holder) {
	if walker.state.awaited == nil {
		return
	}

	for _, current := range holders {
		if effect := walker.effectOn(current); effect != nil && effect.awaited == nil {
			effect.awaited = walker.state.awaited
		}
	}
}

// effectOn is what the summary records about the parameter a holder stands
// for, or nil for another holder.
func (walker *ownershipWalker) effectOn(current *holder) *parameterEffect {
	switch {
	case walker.summary == nil || current.kind != holderParameter:
		return nil
	case current.position == receiverPosition:
		return &walker.summary.receiver
	default:
		return walker.summary.on(current.position)
	}
}

// usesArguments records in a summary that the function uses the object
// arguments, through which it can change and store every argument.
func (walker *ownershipWalker) usesArguments(identifier *shimast.Node) {
	if walker.summary == nil || identifier.Text() != argumentsName || walker.symbolOf(identifier) != nil &&
		walker.symbolOf(identifier).ValueDeclaration() != nil {
		return
	}

	effect := anyEffect()
	effect.kept = walker.placeOf(identifier)
	walker.summary.onEveryArgument(effect)
}

// keep records in a summary that the arguments among holders are stored at a
// place of a declared type that outlives the call.
func (walker *ownershipWalker) keep(holders []*holder, place *keptPlace, declared *shape) {
	for _, current := range holders {
		effect := walker.effectOn(current)
		if effect == nil {
			continue
		}

		effect.loosened = effect.loosened || !walker.analyzer.keepsConditions(declared, current.declared) ||
			writesReadonly(declared, current.declared, map[shapePair]bool{})

		if effect.kept == nil {
			effect.kept = place
		}
	}
}

func (walker *ownershipWalker) placeOf(node *shimast.Node) *keptPlace {
	return &keptPlace{file: walker.file, node: node}
}

// reasonSeparator separates what happened from why it is not allowed.
const reasonSeparator = ": "

// reportUseAfterMove reports CP401, or CP403 after a move into a function
// that can run later: that function still holds the value.
func (walker *ownershipWalker) reportUseAfterMove(identifier *shimast.Node, record *moveRecord) {
	name := nodeText(walker.file, identifier)
	code := diagnostic.UsedAfterMove
	headline := name + " is used after it was moved into " + record.into + " at " + record.location
	suggestion := "read what you need before the move, or pass a new object with the same fields"

	if record.later {
		code = diagnostic.SecondHolder
		headline = name + " is used after it was captured by the function at " + record.location +
			", which can run after " + walker.ending()
		suggestion = "read what you need before the function captures " + name +
			", or capture a new object with the same fields"
	}

	if moved := record.at; moved.Pos() >= identifier.Pos() && shareALoop(moved, identifier) {
		if record.later {
			headline += ","
		}

		headline += " in an earlier iteration of the loop"
	}

	headline += record.stores

	walker.reported[identifier] = true
	walker.report(identifier, code, headline, suggestion)
}

// shareALoop reports whether a loop has both nodes in it, so that the first can
// run before the second although it stands behind it.
func shareALoop(first, second *shimast.Node) bool {
	for parent := second.Parent; parent != nil; parent = parent.Parent {
		if isLoop(parent) && parent.Pos() <= first.Pos() && first.End() <= parent.End() {
			return true
		}
	}

	return false
}

// ending names when the function walked returns, or when the top level of a
// module ends.
func (walker *ownershipWalker) ending() string {
	if walker.function == nil {
		return "the module top level ends"
	}

	return walker.name + " returns"
}

// storedOutside handles a value stored where it outlives the call: a value
// the function owns moves there, any other value gets a second holder.
func (walker *ownershipWalker) storedOutside(value *shimast.Node, place string, declared *shape) {
	holders := walker.holdersOf(value)
	walker.keep(holders, walker.placeOf(value), declared)

	for _, current := range holders {
		if current.owned() && current.mutable {
			walker.markMoved(current, holders, &moveRecord{
				at: value, into: place, location: walker.analyzer.location(walker.file, value),
				stores: "", later: false, declared: declared, element: nil,
			})
		}
	}

	if reasons := notOwnedReasons(holders); reasons != "" {
		walker.report(value, diagnostic.SecondHolder,
			nodeText(walker.file, value)+" is stored in "+place+reasonSeparator+reasons,
			"store a new object with the same fields")
	}
}

// notOwnedReasons says why the function does not own the mutable values
// among holders, or "" when it owns them all.
func notOwnedReasons(holders []*holder) string {
	var reasons []string

	for _, current := range holders {
		if !current.owned() && current.mutable {
			reasons = append(reasons, current.reason())
		}
	}

	return strings.Join(reasons, "; ")
}

// returned handles a returned value: an argument goes back to the caller, and
// a mutable value of anybody else gets a second holder there.
func (walker *ownershipWalker) returned(value *shimast.Node) {
	holders := walker.holdersOf(value)

	for _, current := range holders {
		if effect := walker.effectOn(current); effect != nil && walker.nesting == settings.EmptyLength {
			effect.returned = true
		}
	}

	if reasons := notOwnedReasons(holders); reasons != "" {
		walker.report(value, diagnostic.SecondHolder,
			nodeText(walker.file, value)+" is returned: "+reasons,
			"return a new object with the same fields")
	}
}

// markMoved records that the value of a holder was moved as one of holders.
func (walker *ownershipWalker) markMoved(current *holder, holders []*holder, record *moveRecord) {
	moved := *record
	moved.element = nil

	index := slices.IndexFunc(holders, func(other *holder) bool { return slices.Contains(other.iterated, current) })
	if index >= settings.FirstElement && walker.analyzer.keepsConditions(record.declared, holders[index].declared) {
		moved.element = holders[index]
	}

	walker.state.moved[current] = moved
}

// moveInto moves a value into the place a record describes, or reports CP402
// for the holders the function does not own.
func (walker *ownershipWalker) moveInto(node *shimast.Node, holders []*holder, record *moveRecord, suggestion string) {
	var reasons []string

	for _, current := range holders {
		if reason := walker.notMovable(current); reason != "" {
			reasons = append(reasons, reason)

			continue
		}

		walker.markMoved(current, holders, record)
	}

	if len(reasons) > settings.EmptyLength {
		walker.report(node, diagnostic.MovedBorrow,
			nodeText(walker.file, node)+" cannot be moved into "+record.into+record.stores+reasonSeparator+
				strings.Join(reasons, "; "),
			suggestion)
	}
}

// notMovable says why the value of a holder cannot be moved, or "".
func (walker *ownershipWalker) notMovable(current *holder) string {
	if !current.owned() {
		return current.reason()
	}

	if capturedBy, captured := walker.state.captured[current]; captured {
		return current.name + " is captured by the function at " + walker.analyzer.location(walker.file, capturedBy)
	}

	return ""
}
