package analyze

import (
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/diagnostic"
)

// lentValue is an argument a callee borrows and what the caller knows about
// it after the call: everything it knew (a deeply readonly parameter), or
// the declared type of the parameter (contract), which may not keep the
// argument's own conditions (weaker).
type lentValue struct {
	contract *shape
	value    value
	readonly bool
	weaker   bool
}

// noChange is a lentValue that changes nothing the caller knows.
func noChange(argument value) lentValue {
	return lentValue{contract: nil, value: argument, readonly: false, weaker: false}
}

// lending is what a call does to the objects and arrays it borrows.
// identities are the arguments whose facts the contract gives afterwards:
// passing them to the callee does not expose them.
type lending struct {
	identities map[*identity]bool
	// call names the call in messages: "breakPrice(...)".
	call   string
	values []lentValue
	// before is the epoch before the call.
	before int
}

// add records what a call does to one argument.
func (lent *lending) add(current *lentValue) {
	if current.readonly || current.contract != nil {
		lent.values = append(lent.values, *current)
	}

	if known := identityOf(current.value); known != nil && (current.readonly || current.contract != nil) {
		lent.identities[known] = true
	}
}

// lendingOf decides what the caller knows after a call of an analysed
// function about the objects and arrays it passes. The ownership rules
// (CP403) prove that no other argument holds an object the callee changes, so
// the callee can change it only through its own parameter: an argument it
// only reads keeps every fact, and an argument it changes has the declared
// type of its parameter, which the callee guarantees when it returns (its
// parameters are proven against their types then). A call where a changed
// parameter gets a value the prover does not know is not modelled: the value
// may be anyone's.
func (prover *prover) lendingOf(
	node, declaration *shimast.Node, effects *functionEffects, arguments []value,
) lending {
	call := nodeText(prover.file, calleeOf(node)) + "(...)"
	none := lending{identities: nil, call: call, values: nil, before: prover.epoch}

	if effects == nil {
		return none
	}

	result := lending{identities: map[*identity]bool{}, call: call, values: nil, before: prover.epoch}
	parameters := argumentParameters(declaration)

	for index, argumentNode := range node.Arguments() {
		if index >= len(arguments) || !prover.analyzer.isReference(argumentNode) {
			continue
		}

		lent, modelled := prover.lentAt(parameterAt(parameters, index), argumentNode, arguments[index], effects, index)
		if !modelled {
			return none
		}

		result.add(&lent)
	}

	return result
}

// lentAt is what a call does to the argument at index, and false when the
// call cannot be modelled: a parameter the callee changes gets a value the
// prover does not know.
func (prover *prover) lentAt(
	parameter, argumentNode *shimast.Node, argument value, effects *functionEffects, index int,
) (lentValue, bool) {
	if parameter == nil {
		return noChange(unknownValue()), true
	}

	effect := effects.at(index)

	switch {
	case !lendable(argument, argumentNode, parameter):
		return noChange(argument), !effect.changed
	case !effect.changed && isOuter(argument) && !effects.changesOnlyParameters():
		// The callee can reach it as a variable of the module, too.
		return noChange(argument), true
	case !effect.changed:
		return lentValue{contract: nil, value: argument, readonly: true, weaker: false}, true
	default:
		contract, weaker := prover.parameterContract(parameter, argument)

		return lentValue{contract: contract, value: argument, readonly: false, weaker: weaker}, true
	}
}

// isOuter reports whether a value is a constant declared outside the
// function, or a part of one.
func isOuter(argument value) bool {
	for current := identityOf(argument); current != nil; {
		if current.outer {
			return true
		}

		switch {
		case current.parentObject != nil:
			current = current.parentObject.identity
		case current.parentArray != nil:
			current = current.parentArray.identity
		default:
			return false
		}
	}

	return false
}

// lendable reports whether an argument is an object or an array the prover
// knows, passed to one parameter.
func lendable(argument value, argumentNode, parameter *shimast.Node) bool {
	return (argument.object != nil || argument.array != nil) && argumentNode.Kind != shimast.KindSpreadElement &&
		parameter.AsParameterDeclaration().DotDotDotToken == nil
}

// parameterContract is the declared type a changed parameter gives its
// argument after the call, and whether it does not keep the argument's own
// conditions; nil when the argument keeps what the prover knew without
// ownership: the types do not match, or a weaker type would have to reach the
// container it was read from.
func (prover *prover) parameterContract(parameter *shimast.Node, argument value) (*shape, bool) {
	current := identityOf(argument)
	if current == nil || parameter.Type() == nil {
		return nil, false
	}

	declared, _ := optionalInner(prover.analyzer.shapeOf(parameter.Type()))
	if !sameKind(argument, declared) {
		return nil, false
	}

	own := ownShapeOf(argument)
	weaker := own != nil && !prover.analyzer.preserves(declared, own)

	prover.loosenTo(declared, argument)

	if weaker && (current.parentObject != nil || current.parentArray != nil) {
		// The container it was read from would read it again with its own
		// type: the argument is exposed instead, as without ownership.
		return nil, false
	}

	return declared, weaker
}

// sameKind reports whether a value is an object of an object type or an
// array of an array type.
func sameKind(argument value, declared *shape) bool {
	return argument.object != nil && declared.kind == shapeObject ||
		argument.array != nil && declared.kind == shapeArray
}

// identityOf is the identity of an object or array value, or nil for any
// other value and for one of two objects chosen by a condition.
func identityOf(current value) *identity {
	switch {
	case current.object != nil && current.object.merged == nil:
		return current.object.identity
	case current.array != nil:
		return current.array.identity
	default:
		return nil
	}
}

// ownShapeOf is the declared type an object or array value has, or nil for
// a literal.
func ownShapeOf(current value) *shape {
	switch {
	case current.object != nil:
		return current.object.shape
	case current.array != nil && current.array.element != nil:
		return arrayShapeOf(current.array)
	default:
		return nil
	}
}

// exposeLentParts exposes, before a call, what is known inside the values it
// changes through a weaker type.
func (prover *prover) exposeLentParts(lent lending) {
	for _, current := range lent.values {
		if current.weaker {
			prover.exposeObjectOrArrayParts(current.value)
		}
	}
}

// lend applies what a call did to the values it borrowed, in the epoch
// after the call.
func (prover *prover) lend(lent lending) {
	for _, current := range lent.values {
		if current.readonly {
			prover.renew(current.value, lent.before, map[*identity]bool{})

			continue
		}

		lentIdentity := identityOf(current.value)
		if current.weaker {
			prover.expose(lentIdentity)
		}

		lentIdentity.contract, lentIdentity.contractEpoch, lentIdentity.contractCall = current.contract, prover.epoch,
			lent.call

		if current.value.object != nil {
			clear(current.value.object.cache)
		}
	}
}

// exposeObjectOrArrayParts exposes what is known inside an object or array.
func (prover *prover) exposeObjectOrArrayParts(current value) {
	if current.object != nil {
		prover.exposeObjectParts(current.object)
	} else {
		prover.exposeArrayParts(current.array)
	}
}

// renew keeps everything known about a value in epoch before, and inside
// it, in the current epoch: a readonly borrow did not change it.
func (prover *prover) renew(current value, before int, seen map[*identity]bool) {
	switch {
	case current.object != nil:
		prover.renewObject(current.object, before, seen)
	case current.array != nil:
		prover.renewArray(current.array, before, seen)
	default:
	}
}

func (prover *prover) renewObject(object *objectValue, before int, seen map[*identity]bool) {
	if object.merged != nil {
		prover.renewObject(object.merged.whenTrue, before, seen)
		prover.renewObject(object.merged.whenFalse, before, seen)

		return
	}

	if seen[object.identity] {
		return
	}

	seen[object.identity] = true

	if object.isLiteral && object.epoch == before {
		object.epoch = prover.epoch
	}

	prover.renewFields(object, before, seen)
}

// renewFields keeps the fields of an object read or written in epoch before.
func (prover *prover) renewFields(object *objectValue, before int, seen map[*identity]bool) {
	for name, cached := range object.cache {
		if cached.epoch == before {
			object.cache[name] = cachedField{value: cached.value, epoch: prover.epoch}
		}

		prover.renew(cached.value, before, seen)
	}

	for _, literalField := range object.literal {
		prover.renew(literalField.value, before, seen)
	}
}

func (prover *prover) renewArray(handle *arrayHandle, before int, seen map[*identity]bool) {
	if seen[handle.identity] {
		return
	}

	seen[handle.identity] = true

	if handle.epoch == before {
		handle.epoch = prover.epoch
	}

	for _, read := range handle.snapshot.read {
		prover.renew(read.value, before, seen)
	}

	for _, element := range handle.snapshot.indexed {
		prover.renew(element, before, seen)
	}

	for _, part := range handle.snapshot.parts {
		if part.spread != nil {
			prover.renewArray(part.spread, before, seen)
		} else {
			prover.renew(part.value, before, seen)
		}
	}
}

// borrowedValue is a parameter, or a constant of a module, whose value is an
// object or an array: other code relies on its declared type.
type borrowedValue struct {
	declared *shape
	// name names it in messages: "parameter item", "variable shared".
	name  string
	value value
}

// obligateBorrowedAtExit records, where the function returns, that every
// borrowed value changed through a reference of a type without its
// conditions (a weaker variable, a cast, a callee's weaker parameter) has
// its declared type again: the caller's facts after the call come from it.
func (prover *prover) obligateBorrowedAtExit(node *shimast.Node) {
	prover.obligateBorrowedAt(node, diagnostic.WhenItReturns)
}

// obligateBorrowedAt is obligateBorrowedAtExit where other code runs: when
// the function returns or throws, at an await or a yield (when, the end of
// the obligation's text, says which).
func (prover *prover) obligateBorrowedAt(node *shimast.Node, when string) {
	for index := range prover.borrowed {
		prover.obligateBorrowed(&prover.borrowed[index], node, when)
	}
}

// obligateBorrowedBefore records before a call that every borrowed value
// other code can see during it, or after an exception it ends with, has its
// declared type.
func (prover *prover) obligateBorrowedBefore(node *shimast.Node, effects *functionEffects) {
	prover.obligateBorrowedDuring(node, nodeText(prover.file, calleeOf(node)), effects)
}

// obligateBorrowedDuring does the same for any code called.
func (prover *prover) obligateBorrowedDuring(node *shimast.Node, called string, effects *functionEffects) {
	if effects != nil && !effects.throws && effects.changesNothing() {
		return
	}

	for index := range prover.borrowed {
		borrowed := &prover.borrowed[index]
		if isOuter(borrowed.value) || effects == nil || effects.throws || effects.unknown {
			prover.obligateBorrowed(borrowed, node, diagnostic.WhenItCalls(called))
		}
	}
}

func (prover *prover) obligateBorrowed(borrowed *borrowedValue, node *shimast.Node, when string) {
	current := identityOf(borrowed.value)
	if current == nil || !current.changedThroughAlias(prover.epoch) {
		return
	}

	_, name, _ := strings.Cut(borrowed.name, " ")

	prover.obligateShape(borrowed.declared, borrowed.value, place{
		node:      node,
		target:    target(borrowed.name, when, "leaves "+name, equalsText),
		path:      "",
		condition: nil,
		optional:  false,
	})
}

// trustedValue is a constant declared outside the function: a value of its
// declared type where nothing else can have changed it, an unanalysed value
// otherwise.
func (prover *prover) trustedValue(identifier *shimast.Node, symbol *shimast.Symbol) value {
	symbol = prover.analyzer.withoutAlias(symbol)
	name := identifier.Text()

	if !prover.analyzer.trustedConstant(symbol) {
		return prover.opaqueOf(identifier, name+" (declared outside this function)")
	}

	declared := prover.analyzer.shapeOf(symbol.ValueDeclaration().Type())
	trusted := prover.assumeFresh(declared, name, identifier)

	if known := identityOf(trusted); known != nil {
		known.outer, known.loose = true, true
	}

	prover.escape(name, trusted)
	prover.recordBorrowed("variable "+name, declared, trusted)

	return trusted
}

// trustedConstant reports whether the declared type of a constant always
// holds when a function starts: a constant of a module of the project that is
// declared as an object or an array, that no other variable of the module
// shares and that the module does not give away. Every function that uses it
// is proven to leave it with its declared type.
func (analyzer *Analyzer) trustedConstant(symbol *shimast.Symbol) bool {
	if !analyzer.ownership || symbol == nil || !isConstant(symbol) {
		return false
	}

	if known, found := analyzer.trusted[symbol]; found {
		return known
	}

	declaration := symbol.ValueDeclaration()
	file := sourceFileOf(declaration)

	if declaration.Type() == nil || declaration.Initializer() == nil || !analyzer.isProjectFile(file) ||
		declaration.Parent.Parent.Kind != shimast.KindVariableStatement ||
		declaration.Parent.Parent.Parent.Kind != shimast.KindSourceFile {
		analyzer.trusted[symbol] = false

		return false
	}

	analyzer.findTrusted(file)

	return analyzer.trusted[symbol]
}

// findTrusted finds the trusted constants of a module from the holders at
// the end of its top level.
func (analyzer *Analyzer) findTrusted(file *shimast.SourceFile) {
	walker := analyzer.newOwnershipWalker(file, nil)
	walker.silent = true
	walker.statements(file.Statements.Nodes)

	held := walker.state.timesHeld()

	for symbol, holders := range walker.state.holders {
		declaration := symbol.ValueDeclaration()
		if declaration == nil || declaration.Kind != shimast.KindVariableDeclaration || declaration.Type() == nil {
			continue
		}

		declared, _ := optionalInner(analyzer.shapeOf(declaration.Type()))
		analyzer.trusted[symbol] = (declared.kind == shapeObject || declared.kind == shapeArray) &&
			!slices.ContainsFunc(holders, func(current *holder) bool {
				return held[current] > singleArgument || walker.state.leaves(current)
			})
	}
}

// timesHeld counts the variables that hold the value of each holder.
func (state *ownershipState) timesHeld() map[*holder]int {
	held := map[*holder]int{}

	for _, holders := range state.holders {
		for _, current := range holders {
			held[current]++
		}
	}

	return held
}

// leaves reports whether code outside the module can hold the value of a
// holder of it.
func (state *ownershipState) leaves(current *holder) bool {
	_, moved := state.moved[current]

	return moved || current.kind != holderLocal
}
