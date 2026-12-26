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
// variable it declares, an Owned parameter), the caller (a parameter without
// Owned, which the function borrows, also this in a method), the code around
// the function (a variable declared outside it), the function as a holder of
// what it captured from the function it is written in when that function
// can return before it runs, or nobody the analysis knows (this outside a
// method, a parameter of a nested function in a summary).
type holderKind int

const (
	holderLocal holderKind = iota
	holderOwnedParameter
	holderBorrowedParameter
	holderOuter
	holderCaptured
	holderUnknown
)

// holder is a binding a value can belong to. A local binding's value can
// belong to several holders: const alias = item belongs to alias and to item.
type holder struct {
	symbol *shimast.Symbol
	name   string
	kind   holderKind
	// mutable marks a value whose declared type can be an object or an array
	// that code can change: its type is a condition the prover relies on, so a
	// second holder of it could break it.
	mutable bool
}

// owned reports whether the function owns the value of the holder: it may
// move, store or return it.
func (current *holder) owned() bool {
	return current.kind == holderLocal || current.kind == holderOwnedParameter
}

// reason says why the function does not own the value of a holder.
func (current *holder) reason() string {
	switch current.kind {
	case holderBorrowedParameter:
		if current.symbol == nil {
			return current.name + " is an implicit parameter without Owned"
		}

		return current.name + " is a parameter without Owned"
	case holderOuter:
		return current.name + " is declared outside this function"
	case holderCaptured:
		return current.name + " is captured from the function this function is written in, " +
			"and this function can run more than once"
	default:
		return current.name + " is not owned by this function"
	}
}

// moveRecord is where a holder's value was moved, for messages. later marks
// a move into a function that can run after the function walked returns:
// that function still holds the value, so a later use is a second holder.
type moveRecord struct {
	at       *shimast.Node
	into     string
	location string
	later    bool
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

	for current, record := range other.moved {
		if _, found := merged.moved[current]; !found {
			merged.moved[current] = record
		}
	}

	for current, node := range other.captured {
		if _, found := merged.captured[current]; !found {
			merged.captured[current] = node
		}
	}

	return merged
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
// execution order and applies the ownership rules: an Owned parameter takes
// ownership and the variable passed cannot be used afterwards (CP401); only
// a value the function owns can be moved (CP402); a value it borrows must not
// get a second holder: stored where it outlives the call, returned, or lent
// together with a part of it to one call (CP403); a function that can run
// after the call returns holds the mutable values it captures, so a value
// used after such a capture has two holders (CP403). In summary mode it
// reports nothing and records summaryFacts.
type ownershipWalker struct {
	analyzer *Analyzer
	file     *shimast.SourceFile
	// function is the function walked, or nil for the top level of a module.
	function *shimast.Node
	state    *ownershipState
	summary  *summaryFacts
	holders  map[*shimast.Symbol]*holder
	receiver *holder
	// escapingFunctions remembers, for each local function binding, whether it
	// is used other than by calling it.
	escapingFunctions map[*shimast.Symbol]bool
	reported          map[*shimast.Node]bool
	// awaitReported holds the borrowed values already reported as used after
	// an await.
	awaitReported   map[*holder]bool
	statementKinds  map[shimast.Kind]func(statement *shimast.Node) bool
	expressionKinds map[shimast.Kind]func(expression *shimast.Node)
	holderKinds     map[shimast.Kind]func(expression *shimast.Node) []*holder
	name            string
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
		holders: map[*shimast.Symbol]*holder{}, escapingFunctions: map[*shimast.Symbol]bool{},
		reported: map[*shimast.Node]bool{}, awaitReported: map[*holder]bool{}, name: name, receiverTyped: false,
		receiver:       nil,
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
	for _, parameter := range argumentParameters(function) {
		walker.bindTo(parameter.Name(), nil)
	}

	body := function.Body()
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
// not a variable or a parameter in a source the plugin analyses. A variable
// declared in another file, such as the standard library (document, window) or
// a declaration file, belongs to code the plugin does not analyse, like the
// values such code returns. An imported variable has no holder either: its name
// in the importing file is a symbol of its own without a value declaration.
func (walker *ownershipWalker) holderOf(symbol *shimast.Symbol) *holder {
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
	created := &holder{
		symbol: symbol, name: symbol.Name(), kind: holderOuter,
		mutable: walker.analyzer.mutableDeclaration(declaration),
	}
	created.kind = walker.parameterKind(declaration)

	return created
}

// parameterKind is who holds the value of a parameter: the function walked
// (Owned) or its caller when it is a parameter of the function walked, the
// function walked when it captured it by a move, nobody the analysis knows
// for a parameter of a nested function, the code around it otherwise.
func (walker *ownershipWalker) parameterKind(declaration *shimast.Node) holderKind {
	owned := walker.analyzer.isOwnedMarker(declaration.Type())
	owner := enclosingFunction(declaration)
	ownParameter := walker.function != nil && owner == walker.function

	switch {
	case ownParameter && owned:
		return holderOwnedParameter
	case ownParameter:
		return holderBorrowedParameter
	case walker.function == nil || inside(declaration, walker.function):
		return holderUnknown
	case owned && walker.capturedByMove(owner):
		return holderCaptured
	default:
		return holderOuter
	}
}

func (walker *ownershipWalker) variableHolder(symbol *shimast.Symbol, declaration *shimast.Node) *holder {
	created := &holder{
		symbol: symbol, name: symbol.Name(), kind: holderOuter,
		mutable: walker.analyzer.mutableDeclaration(declaration),
	}

	switch owner := enclosingFunction(declaration); {
	case walker.function == nil && owner == nil,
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
// a constructor, an accessor and a function that declares a this parameter,
// this is an implicit parameter: borrowed, unless the this parameter is
// declared Owned. Anywhere else (an arrow function, which uses the this of
// the function it is written in, the module top level) nobody the analysis
// knows holds it. Without a declared this parameter, whether the value can
// change is decided from the type of the first this (receiverHolders).
func (walker *ownershipWalker) receiverHolder() *holder {
	receiver := &holder{symbol: nil, name: thisKeyword, kind: holderUnknown, mutable: false}
	if walker.function == nil {
		return receiver
	}

	if parameter := thisParameterOf(walker.function); parameter != nil {
		receiver.kind = holderBorrowedParameter
		if walker.analyzer.isOwnedMarker(parameter.Type()) {
			receiver.kind = holderOwnedParameter
		}

		receiver.mutable = walker.analyzer.mutableShape(walker.analyzer.shapeOf(parameter.Type()))
		walker.receiverTyped = true

		return receiver
	}

	switch walker.function.Kind {
	case shimast.KindMethodDeclaration, shimast.KindConstructor, shimast.KindGetAccessor, shimast.KindSetAccessor:
		receiver.kind = holderBorrowedParameter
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
// or by its TypeScript type when it declares none.
func (analyzer *Analyzer) mutableDeclaration(declaration *shimast.Node) bool {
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
	case shapeScalar, shapeLiteral, shapeTypeof, shapeFunction, shapePattern, shapeNever:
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

	name.ForEachChild(func(child *shimast.Node) bool {
		if child.Kind == shimast.KindBindingElement {
			walker.bindTo(child.Name(), from)
		} else if !isTypeNode(child) {
			walker.bindTo(child, from)
		}

		return false
	})
}

// bindName binds one identifier: its value is new, apart from what it is
// read from.
func (walker *ownershipWalker) bindName(name *shimast.Node, from []*holder) {
	symbol := walker.symbolOf(name)
	if own := walker.holderOf(symbol); own != nil {
		walker.state.holders[symbol] = unionOfHolders([]*holder{own}, from)
		delete(walker.state.moved, own)
	}
}

func (walker *ownershipWalker) symbolOf(identifier *shimast.Node) *shimast.Symbol {
	return walker.analyzer.checker.GetSymbolAtLocation(identifier)
}

// shorthandSymbol is the variable a shorthand property { name } reads.
func (walker *ownershipWalker) shorthandSymbol(property *shimast.Node) *shimast.Symbol {
	return walker.analyzer.checker.GetShorthandAssignmentValueSymbol(property)
}

// report reports an ownership diagnostic, except in a summary.
func (walker *ownershipWalker) report(node *shimast.Node, code diagnostic.Code, headline, suggestion string) {
	if walker.summary != nil {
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
	if walker.summary != nil || walker.reported[identifier] {
		return
	}

	for _, current := range holders {
		if record, moved := walker.state.moved[current]; moved {
			walker.reportUseAfterMove(identifier, record)

			return
		}
	}

	walker.usedAfterAwait(identifier, holders)
}

// usedAfterAwait reports CP402 for a mutable value the function borrows that
// is used after an await. The part of an async function after an await runs
// after the function returned its promise, when the caller can use the
// value again: it is a function that runs later, and a borrowed value cannot
// move into one. A value of a variable declared outside the function is left
// to the rules that already apply to it.
func (walker *ownershipWalker) usedAfterAwait(identifier *shimast.Node, holders []*holder) {
	awaited := walker.state.awaited
	if awaited == nil || walker.function == nil {
		return
	}

	for _, current := range holders {
		if current.kind == holderBorrowedParameter && current.mutable && !walker.awaitReported[current] {
			walker.awaitReported[current] = true
			walker.reportUsedAfterAwait(identifier, current, awaited)
		}
	}
}

// reportUsedAfterAwait reports CP402 for a borrowed value used after the
// await awaited, which can be in an earlier iteration of a loop.
func (walker *ownershipWalker) reportUsedAfterAwait(identifier *shimast.Node, current *holder, awaited *shimast.Node) {
	headline := nodeText(walker.file, identifier) + " cannot be moved into the part of " + walker.name +
		" after the await at " + walker.analyzer.location(walker.file, awaited) + ", which runs after " +
		walker.ending()

	if awaited.Pos() >= identifier.Pos() {
		headline += ", in an earlier iteration of the loop"
	}

	walker.report(identifier, diagnostic.MovedBorrow, headline+reasonSeparator+current.reason(),
		"declare the parameter as Owned to take ownership, or use it only before the first await")
}

// reasonSeparator separates what happened from why it is not allowed.
const reasonSeparator = ": "

// reportUseAfterMove reports CP401, or CP403 after a move into a function
// that can run later: that function still holds the value.
func (walker *ownershipWalker) reportUseAfterMove(identifier *shimast.Node, record moveRecord) {
	name := nodeText(walker.file, identifier)
	code := diagnostic.UsedAfterMove
	headline := name + " is used after it was moved into " + record.into + " at " + record.location
	suggestion := "use the value the callee returns, or pass a new value instead of " + name

	if record.later {
		code = diagnostic.SecondHolder
		headline = name + " is used after it was captured by the function at " + record.location +
			", which can run after " + walker.ending()
		suggestion = "read what you need before the function captures " + name +
			", or capture a new object with the same fields"
	}

	movedValue := record.at
	if movedValue.Pos() >= identifier.Pos() {
		if record.later {
			headline += ","
		}

		headline += " in an earlier iteration of the loop"
	}

	walker.reported[identifier] = true
	walker.report(identifier, code, headline, suggestion)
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
// the function owns moves there, a value it borrows gets a second holder.
func (walker *ownershipWalker) storedOutside(value *shimast.Node, place string) {
	holders := walker.holdersOf(value)
	for _, current := range holders {
		if current.owned() {
			walker.state.moved[current] = moveRecord{
				at: value, into: place, location: walker.analyzer.location(walker.file, value), later: false,
			}
		}
	}

	if reasons := borrowedReasons(holders); reasons != "" {
		walker.report(value, diagnostic.SecondHolder,
			nodeText(walker.file, value)+" is stored in "+place+reasonSeparator+reasons,
			"declare the parameter as Owned to take ownership, or store a new object with the same fields")
	}
}

// borrowedReasons says why the function does not own the mutable values
// among holders, or "" when it owns them all.
func borrowedReasons(holders []*holder) string {
	var reasons []string

	for _, current := range holders {
		if !current.owned() && current.mutable {
			reasons = append(reasons, current.reason())
		}
	}

	return strings.Join(reasons, "; ")
}

// returned handles a returned value: a value the function borrows gets a
// second holder in the caller.
func (walker *ownershipWalker) returned(value *shimast.Node) {
	if reasons := borrowedReasons(walker.holdersOf(value)); reasons != "" {
		walker.report(value, diagnostic.SecondHolder,
			nodeText(walker.file, value)+" is returned: "+reasons,
			"declare the parameter as Owned to take ownership, or return a new object with the same fields")
	}
}

// moved moves the value of an argument into an Owned parameter: a value the
// function owns cannot be used afterwards; any other value cannot be moved.
func (walker *ownershipWalker) moved(argument *shimast.Node, holders []*holder, into string) {
	record := moveRecord{
		at: argument, into: into, location: walker.analyzer.location(walker.file, argument), later: false,
	}
	walker.moveInto(argument, holders, &record,
		"declare the parameter of this function as Owned, or pass a new object with the same fields")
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

		walker.state.moved[current] = *record
	}

	if len(reasons) > settings.EmptyLength {
		walker.report(
			node,
			diagnostic.MovedBorrow,
			nodeText(
				walker.file,
				node,
			)+" cannot be moved into "+record.into+reasonSeparator+strings.Join(
				reasons,
				"; ",
			),
			suggestion,
		)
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
