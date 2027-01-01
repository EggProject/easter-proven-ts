package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// The result of sort and toSorted is in the order of the comparator when this one compares the
// elements consistently (ECMAScript, SortIndexedProperties). first - second does for numbers that
// are not NaN: two different ones never have the difference 0, and the sign of it is that of their
// order, also when it is infinite.

// elementOrder is the order of the elements of a sorted array: that of the numbers that the
// comparator subtracts, which an element gives through the members read, or as itself.
type elementOrder struct {
	members []*shimast.Node
	epoch   int
	// isFalling is set for second - first.
	isFalling bool
	// showsAll is set when the function reads the array from before the sort nowhere else.
	showsAll bool
}

// orderOf is the order that a call of sort or toSorted gives to an array, or nil.
func (prover *prover) orderOf(call *shimast.Node, source *arrayHandle) *elementOrder {
	if len(call.Arguments()) != singleArgument {
		return nil
	}

	order := subtractedOrder(skipOuter(call.Arguments()[settings.FirstElement]))
	if order == nil {
		return nil
	}

	order.epoch = prover.epoch
	order.showsAll = isMemberAccess(calleeOf(call)) && prover.isReadOnce(calleeOf(call).Expression(), call)
	index, snapshot := prover.anyIndex(), prover.snapshotOf(source)
	element := prover.readAt(snapshot, source.label, &index, nil)

	number, found := prover.orderedBy(order, element.value)
	if !found || !prover.proves(
		prover.allPositions(), slices.Concat(prover.path, []smt.Term{element.inBounds}), smt.Not(smt.IsNaN(number)),
	) {
		return nil
	}

	return order
}

// subtractedOrder is the order of a comparator that gives the difference of its parameters, or of
// the same member of both, or nil.
func subtractedOrder(comparator *shimast.Node) *elementOrder {
	result := callbackResult(comparator)
	if result == nil {
		return nil
	}

	result = skipOuter(result)
	if result.Kind != shimast.KindBinaryExpression ||
		result.AsBinaryExpression().OperatorToken.Kind != shimast.KindMinusToken {
		return nil
	}

	left, right := memberChain(result.AsBinaryExpression().Left), memberChain(result.AsBinaryExpression().Right)
	names, parameters := []string{left.name, right.name}, comparator.Parameters()
	rising := []string{declarationName(parameters[settings.FirstElement]), declarationName(parameters[singleArgument])}
	falling := []string{rising[singleArgument], rising[settings.FirstElement]}
	isFalling := slices.Equal(names, falling)

	if !isFalling && !slices.Equal(names, rising) || !slices.EqualFunc(left.members, right.members, haveOneName) {
		return nil
	}

	return &elementOrder{members: left.members, epoch: noEpoch, isFalling: isFalling, showsAll: false}
}

func haveOneName(first, second *shimast.Node) bool {
	return first.Name().Text() == second.Name().Text()
}

// membersRead is the variable from which an expression reads members by their names, or "", and
// these reads, the first one first.
type membersRead struct {
	name    string
	members []*shimast.Node
}

func memberChain(expression *shimast.Node) membersRead {
	var members []*shimast.Node

	read := skipOuter(expression)
	for read.Kind == shimast.KindPropertyAccessExpression {
		members = append(members, read)
		read = skipOuter(read.Expression())
	}

	slices.Reverse(members)

	if read.Kind != shimast.KindIdentifier {
		return membersRead{name: "", members: nil}
	}

	return membersRead{name: read.Text(), members: members}
}

// orderedBy is the number by which an element has its place in the order.
func (prover *prover) orderedBy(order *elementOrder, element value) (smt.Term, bool) {
	prover.at(order.epoch, func() {
		for _, member := range order.members {
			if element.object == nil || element.mayBeAbsent() {
				element = unknownValue()

				return
			}

			element = prover.readField(element.object, member.Name().Text(), member)
		}
	})

	return element.term, element.isScalar() && element.term.Sort == smt.Float && !element.mayBeAbsent()
}

// inOrder relates an element read of a sorted array to those read before.
func (prover *prover) inOrder(snapshot *arraySnapshot, label string, read *readElement) {
	number, found := prover.orderedBy(snapshot.order, read.value)
	if !found || read.index == nil {
		return
	}

	for position := range snapshot.read {
		earlier := &snapshot.read[position]
		if earlier.index == nil {
			continue
		}

		other, isOrdered := prover.orderedBy(snapshot.order, earlier.value)
		if !isOrdered {
			continue
		}

		prover.assume([]smt.Term{
			snapshot.order.between(read, earlier, number, other), snapshot.order.between(earlier, read, other, number),
		}, label+": the order of the sorted elements")
	}
}

// between says that an element in front of another one comes first in the order.
func (order *elementOrder) between(front, behind *readElement, first, second smt.Term) smt.Term {
	operator := settings.LessOrEqual
	if order.isFalling {
		operator = settings.GreaterOrEqual
	}

	return implies(
		smt.And(front.inBounds, behind.inBounds, compared(settings.LessThan, front.index.term, behind.index.term)),
		smt.Compare(operator, first, second),
	)
}

// putInOrder gives a sorted copy of an array its order, when it is known.
func (prover *prover) putInOrder(sorted *arraySnapshot, source *arrayHandle, order *elementOrder) {
	if order == nil {
		return
	}

	sorted.order = order
	sorted.at = func(index elementIndex) (value, []smt.Term, bool) {
		element, isKnown := prover.sortedElement(order, source, index, sorted.length)

		return element, nil, isKnown
	}
}

// sortingChange is what sorting in place does to an array.
func (prover *prover) sortingChange(list *arrayHandle, order *elementOrder) *listChange {
	return &listChange{list: list, derive: func(earlier *earlierList) listContents {
		return prover.sortedContents(earlier, order)
	}}
}

// sortedContents are the contents of an array after it was sorted in place.
func (prover *prover) sortedContents(earlier *earlierList, order *elementOrder) listContents {
	contents := keepsLength(earlier)
	if order == nil {
		return contents
	}

	contents.order = order
	contents.at = func(index elementIndex) (value, bool) {
		return prover.sortedElement(order, earlier.handle, index, contents.length)
	}

	return contents
}

// sortedElement is the element at an index of a sorted array. The one that the array had there
// before is a witness when nothing else shows the elements before: an array that was in order
// already has the same ones after the sort.
func (prover *prover) sortedElement(
	order *elementOrder, source *arrayHandle, index elementIndex, length smt.Term,
) (value, bool) {
	label := source.label + "[" + index.text + "] of the sorted array"
	isIn := index.isIn(length)

	element, facts := prover.copiedElement(order.epoch, source, nil, label, isIn)
	if !element.isKnown() {
		return unknownValue(), false
	}

	prover.assume([]smt.Term{implies(isIn, smt.And(facts...))}, label+": an element of the array")
	sorted := prover.unordered(element, label)

	if order.showsAll && element.isScalar() && !element.mayBeAbsent() {
		before := prover.copiedElementAt(order.epoch, source, index)
		witness := smt.Equal(sorted.term, before.term)
		prover.opaque[len(prover.opaque)-singleArgument].witness = &witness
	}

	return sorted, true
}

// isReadOnce reports whether an expression is a parameter that the function names nowhere else,
// and that it reads once, for the place that the expression belongs to.
func (prover *prover) isReadOnce(expression, place *shimast.Node) bool {
	expression = skipOuter(expression)
	if expression.Kind != shimast.KindIdentifier {
		return false
	}

	symbol := prover.symbolOf(expression)
	if symbol == nil || symbol.ValueDeclaration() == nil ||
		symbol.ValueDeclaration().Kind != shimast.KindParameter {
		return false
	}

	function := functionAround(expression)
	if functionAround(symbol.ValueDeclaration()) != function || isInLoop(place) {
		return false
	}

	uses := prover.analyzer.usesIn(sourceFileOf(expression)).places[symbol]

	return !slices.ContainsFunc(uses, func(use *shimast.Node) bool {
		return use != expression && use != symbol.ValueDeclaration().Name()
	})
}

// isInLoop reports whether a loop of its function runs a node.
func isInLoop(node *shimast.Node) bool {
	for around := node.Parent; around != nil && !shimast.IsFunctionLike(around); around = around.Parent {
		if isLoop(around) {
			return true
		}
	}

	return false
}
