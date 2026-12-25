package analyze

import (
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

	if current.contract != nil {
		lent.identities[identityOf(current.value)] = true
	}
}

// noLending is a call that is not modelled as a borrow.
func (prover *prover) noLending(node *shimast.Node) lending {
	call := nodeText(prover.file, skipOuter(node.Expression())) + "(...)"

	return lending{identities: nil, call: call, values: nil, before: prover.epoch}
}

// lendingOf decides what the caller knows after a call of an analysed
// function about the objects and arrays it passes. With ownership a callee
// that changes only its arguments for mutable parameters
// (changesOnlyItsParameters) can change an argument only through its own
// parameter, and the ownership rules (CP403) prove that no other argument
// holds it: an argument for a deeply readonly parameter keeps every fact, an
// argument for another parameter has the parameter's declared type, which
// the callee guarantees when it returns (its borrowed parameters are proven
// against their types then). A call where a mutable parameter gets a value
// the prover does not know is not modelled: the value may be anyone's.
func (prover *prover) lendingOf(node, declaration *shimast.Node, arguments []value) lending {
	none := prover.noLending(node)

	if !prover.analyzer.ownership || !prover.analyzer.changesOnlyItsParameters(declaration) {
		return none
	}

	result := lending{identities: map[*identity]bool{}, call: none.call, values: nil, before: prover.epoch}
	parameters := argumentParameters(declaration)

	for index, argumentNode := range node.Arguments() {
		lent, modelled := prover.lentAt(parameterAt(parameters, index), argumentNode, arguments, index)
		if !modelled {
			return none
		}

		result.add(&lent)
	}

	return result
}

// lentAt is what a call does to the argument at index, and false when the
// call cannot be modelled: a mutable parameter gets a value the prover does
// not know.
func (prover *prover) lentAt(parameter, argumentNode *shimast.Node, arguments []value, index int) (lentValue, bool) {
	if parameter == nil || index >= len(arguments) || !prover.analyzer.isReference(argumentNode) {
		return noChange(unknownValue()), true
	}

	argument := arguments[index]
	readonly := prover.analyzer.readonlyParameter(parameter)

	switch {
	case !lendable(argument, argumentNode, parameter):
		return noChange(argument), readonly
	case readonly:
		return lentValue{contract: nil, value: argument, readonly: true, weaker: false}, true
	default:
		contract, weaker := prover.parameterContract(parameter, argument)

		return lentValue{contract: contract, value: argument, readonly: false, weaker: weaker}, true
	}
}

// lendable reports whether an argument is an object or an array the prover
// knows, passed to one parameter.
func lendable(argument value, argumentNode, parameter *shimast.Node) bool {
	return (argument.object != nil || argument.array != nil) && argumentNode.Kind != shimast.KindSpreadElement &&
		parameter.AsParameterDeclaration().DotDotDotToken == nil
}

// parameterContract is the declared type a mutable parameter gives its
// argument after the call, and whether it does not keep the argument's own
// conditions; nil when the argument keeps what the prover knew without
// ownership: it moved (Owned), the types do not match, or a weaker type
// would have to reach the container it was read from.
func (prover *prover) parameterContract(parameter *shimast.Node, argument value) (*shape, bool) {
	current := identityOf(argument)
	declared, _ := optionalInner(prover.analyzer.shapeOf(parameter.Type()))

	if current == nil || prover.analyzer.isOwnedMarker(parameter.Type()) || !sameKind(argument, declared) {
		return nil, false
	}

	own := ownShapeOf(argument)
	weaker := own != nil && !prover.analyzer.preserves(declared, own)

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
			prover.exposeObjectOrArrayParts(current.value)
			prover.expose(lentIdentity)
		}

		lentIdentity.contract, lentIdentity.contractEpoch, lentIdentity.contractCall = current.contract, prover.epoch,
			lent.call

		if current.value.object != nil {
			current.value.object.forgetAfter(lent.before)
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
	for _, fields := range object.cache {
		for index := range fields {
			if cached := &fields[index]; cached.holdsIn(before) {
				cached.last = max(cached.last, prover.epoch)
				prover.renew(cached.value, before, seen)
			}
		}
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
		handle.identity.snapshots[before] = handle.snapshot
		handle.epoch = prover.epoch
	}

	prover.renewElements(handle.snapshot, before, seen)
}

// renewElements keeps the elements known in a snapshot. An array literal holds
// the elements its spread arrays had when it was made, not those arrays.
func (prover *prover) renewElements(snapshot *arraySnapshot, before int, seen map[*identity]bool) {
	for _, read := range snapshot.read {
		prover.renew(read.value, before, seen)
	}

	for _, element := range snapshot.indexed {
		prover.renew(element, before, seen)
	}

	for _, part := range snapshot.parts {
		if part.spread != nil {
			prover.renewElements(part.spread.knownAt(part.epoch), before, seen)
		} else {
			prover.renew(part.value, before, seen)
		}
	}
}

// borrowedParameter is a parameter without Owned whose value is an object or
// an array: its caller relies on its declared type after the call.
type borrowedParameter struct {
	declared *shape
	name     string
	value    value
}

// obligateBorrowedAtExit records, where the function returns, that every
// borrowed parameter changed through a reference of a type without its
// conditions (a weaker variable, a cast, a callee's weaker parameter) has
// its declared type again: the caller's facts after the call come from it.
func (prover *prover) obligateBorrowedAtExit(node *shimast.Node) {
	prover.obligateBorrowedAt(node, diagnostic.WhenItReturns)
}

// obligateBorrowedAt is obligateBorrowedAtExit where the caller runs again:
// when the function returns, or at an await (when, the end of the
// obligation's text, says which).
func (prover *prover) obligateBorrowedAt(node *shimast.Node, when string) {
	for _, parameter := range prover.borrowed {
		current := identityOf(parameter.value)
		if current == nil || !current.changedThroughAlias(prover.epoch) {
			continue
		}

		prover.obligateShape(parameter.declared, parameter.value, place{
			node: node,
			target: target(
				"parameter "+parameter.name,
				when,
				"leaves "+parameter.name,
				equalsText,
			),
			path:      "",
			condition: nil,
			optional:  false,
		})
	}
}
