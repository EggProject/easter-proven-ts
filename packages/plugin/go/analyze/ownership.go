package analyze

import (
	"maps"
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/diagnostic"
)

// holderKind is who holds a value a function uses: the function itself (a
// variable it declares, an Owned parameter), the caller (a parameter without
// Owned, which the function borrows), the code around the function (a
// variable declared outside it), or nobody the analysis knows (this, a
// parameter of a nested function in a summary).
type holderKind int

const (
	holderLocal holderKind = iota
	holderOwnedParameter
	holderBorrowedParameter
	holderOuter
	holderUnknown
)

// holder is a binding a value can belong to. A local binding's value can
// belong to several holders: const alias = item belongs to alias and to item.
type holder struct {
	symbol *shimast.Symbol
	name   string
	kind   holderKind
	// tracked marks a borrowed parameter or an outer variable whose declared
	// type has a contract inside an object or an array: storing or returning
	// it is a second holder of facts the prover relies on.
	tracked bool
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
		return current.name + " is a parameter without Owned"
	case holderOuter:
		return current.name + " is declared outside this function"
	default:
		return current.name + " is not owned by this function"
	}
}

// moveRecord is where a holder's value was moved, for messages.
type moveRecord struct {
	at       *shimast.Node
	into     string
	location string
}

// ownershipState is what the walk knows at one point of a function: the
// holders of each local binding, the holders whose value was moved, and the
// holders a nested function that can run later captured.
type ownershipState struct {
	holders  map[*shimast.Symbol][]*holder
	moved    map[*holder]moveRecord
	captured map[*holder]*shimast.Node
}

func newOwnershipState() *ownershipState {
	return &ownershipState{
		holders:  map[*shimast.Symbol][]*holder{},
		moved:    map[*holder]moveRecord{},
		captured: map[*holder]*shimast.Node{},
	}
}

func (state *ownershipState) copied() *ownershipState {
	copied := newOwnershipState()
	for symbol, holders := range state.holders {
		copied.holders[symbol] = slices.Clone(holders)
	}

	maps.Copy(copied.moved, state.moved)
	maps.Copy(copied.captured, state.captured)

	return copied
}

// mergedWith joins the states of two paths: a binding belongs to the holders
// of both, and a holder moved or captured on one path is moved or captured.
func (state *ownershipState) mergedWith(other *ownershipState) *ownershipState {
	merged := state.copied()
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
// get a second holder: stored where it outlives the call, returned, captured
// by a function that escapes, or lent together with a part of it to one call
// (CP403). In summary mode it reports nothing and records summaryFacts.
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
	statementKinds    map[shimast.Kind]func(statement *shimast.Node) bool
	expressionKinds   map[shimast.Kind]func(expression *shimast.Node)
	holderKinds       map[shimast.Kind]func(expression *shimast.Node) []*holder
	name              string
}

func (analyzer *Analyzer) newOwnershipWalker(file *shimast.SourceFile, function *shimast.Node) *ownershipWalker {
	name := "module top level"
	if function != nil {
		name = functionName(function)
	}

	walker := &ownershipWalker{
		analyzer: analyzer, file: file, function: function, state: newOwnershipState(), summary: nil,
		holders: map[*shimast.Symbol]*holder{}, escapingFunctions: map[*shimast.Symbol]bool{},
		reported: map[*shimast.Node]bool{}, name: name,
		receiver:       &holder{symbol: nil, name: "this", kind: holderUnknown, tracked: false},
		statementKinds: nil, expressionKinds: nil, holderKinds: nil,
	}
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
	for _, parameter := range function.Parameters() {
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
// not a variable or a parameter.
func (walker *ownershipWalker) holderOf(symbol *shimast.Symbol) *holder {
	if symbol == nil || symbol.ValueDeclaration() == nil {
		return nil
	}

	if known, found := walker.holders[symbol]; found {
		return known
	}

	var created *holder

	switch declaration := symbol.ValueDeclaration(); declaration.Kind {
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
	created := &holder{symbol: symbol, name: symbol.Name(), kind: holderOuter, tracked: false}

	switch owner := enclosingFunction(declaration); {
	case walker.function != nil && owner == walker.function && walker.analyzer.isOwnedMarker(declaration.Type()):
		created.kind = holderOwnedParameter
	case walker.function != nil && owner == walker.function:
		created.kind = holderBorrowedParameter
	case walker.function == nil || inside(declaration, walker.function):
		created.kind = holderUnknown
	default:
	}

	if declaration.Type() != nil {
		created.tracked = walker.analyzer.trackedShape(walker.analyzer.shapeOf(declaration.Type()))
	}

	return created
}

func (walker *ownershipWalker) variableHolder(symbol *shimast.Symbol, declaration *shimast.Node) *holder {
	created := &holder{symbol: symbol, name: symbol.Name(), kind: holderOuter, tracked: false}

	switch {
	case walker.function == nil && enclosingFunction(declaration) == nil,
		walker.function != nil && inside(declaration, walker.function):
		created.kind = holderLocal
	case declaration.Kind == shimast.KindVariableDeclaration && declaration.Type() != nil:
		created.tracked = walker.analyzer.trackedShape(walker.analyzer.shapeOf(declaration.Type()))
	default:
	}

	return created
}

// trackedShape reports whether a declared type has a contract inside an
// object or an array: a value of it carries facts another holder could break.
func (analyzer *Analyzer) trackedShape(declared *shape) bool {
	inner, _ := optionalInner(declared)

	switch inner.kind {
	case shapeScalar, shapeLiteral, shapeTypeof, shapeFunction, shapeAnything:
		return false
	default:
		return analyzer.hasConditions(inner)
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
	if walker.summary != nil || walker.reported[identifier] {
		return
	}

	for _, current := range walker.state.holders[symbol] {
		if record, moved := walker.state.moved[current]; moved {
			walker.reportUseAfterMove(identifier, record)

			return
		}
	}
}

// reportUseAfterMove reports CP401.
func (walker *ownershipWalker) reportUseAfterMove(identifier *shimast.Node, record moveRecord) {
	headline := identifier.Text() + " is used after it was moved into " + record.into + " at " + record.location

	movedValue := record.at
	if movedValue.Pos() >= identifier.Pos() {
		headline += " in an earlier iteration of the loop"
	}

	walker.reported[identifier] = true
	walker.report(identifier, diagnostic.UsedAfterMove, headline,
		"use the value the callee returns, or pass a new value instead of "+identifier.Text())
}

// storedOutside handles a value stored where it outlives the call: a value
// the function owns moves there, a value it borrows gets a second holder.
func (walker *ownershipWalker) storedOutside(value *shimast.Node, place string) {
	holders := walker.holdersOf(value)
	for _, current := range holders {
		if current.owned() {
			walker.state.moved[current] = moveRecord{
				at: value, into: place, location: walker.analyzer.location(walker.file, value),
			}
		}
	}

	if reasons := borrowedReasons(holders); reasons != "" {
		walker.report(value, diagnostic.SecondHolder,
			nodeText(walker.file, value)+" is stored in "+place+": "+reasons,
			"declare the parameter as Owned to take ownership, or store a new object with the same fields")
	}
}

// borrowedReasons says why the function does not own the tracked values
// among holders, or "" when it owns them all.
func borrowedReasons(holders []*holder) string {
	var reasons []string

	for _, current := range holders {
		if !current.owned() && current.tracked {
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
	var reasons []string

	for _, current := range holders {
		if reason := walker.notMovable(current); reason != "" {
			reasons = append(reasons, reason)

			continue
		}

		walker.state.moved[current] = moveRecord{
			at: argument, into: into, location: walker.analyzer.location(walker.file, argument),
		}
	}

	if len(reasons) > emptyLength {
		walker.report(argument, diagnostic.MovedBorrow,
			nodeText(walker.file, argument)+" cannot be moved into "+into+": "+strings.Join(reasons, "; "),
			"declare the parameter of this function as Owned, or pass a new object with the same fields")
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
