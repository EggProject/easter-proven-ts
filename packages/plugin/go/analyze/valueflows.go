package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// flowKind is how the value of one place of a function gets to another one.
type flowKind int

const (
	// copiedFlow is a second name: both places can have the same object.
	copiedFlow flowKind = iota
	// partFlow reads a part: the object of the target can be a part of that of
	// the source.
	partFlow
	// functionFlow reads a function: it is no part of the object, but a function
	// that captured a value goes on holding it.
	functionFlow
	// storedFlow stores: the object of the target holds that of the source.
	storedFlow
	// capturedFlow is storedFlow into a function that captures the source, and
	// enclosedFlow is copiedFlow of a result that holds such a function.
	capturedFlow
	enclosedFlow
)

func (kind flowKind) stores() bool { return kind == storedFlow || kind == capturedFlow }

// encloses reports whether a function that captured the value goes this way.
func (kind flowKind) encloses() bool { return kind == capturedFlow || kind == enclosedFlow }

// reads reports whether the target can be a part of the source.
func (kind flowKind) reads() bool { return kind == partFlow || kind == functionFlow }

// valueFlow is a way a value goes inside a function. The groups join the
// places that can share an object, in both directions: that is enough for what
// can be written. Who holds a value after the call needs the direction, because
// a value read from a variable of the module and a value stored there share the
// same group, and only the second one outlives the call.
type valueFlow struct {
	// other is the source for the flows into a place, and the target for the
	// flows out of it.
	other *valueGroup
	// place is where a value is stored.
	place *shimast.Node
	kind  flowKind
}

// flow records a way from one place to another; either can be nil, which is a
// value that is no object.
func (*groupReader) flow(source, target *valueGroup, kind flowKind, place *shimast.Node) {
	if source == nil || target == nil || source == target {
		return
	}

	source.leaving = append(source.leaving, valueFlow{other: target, place: place, kind: kind})
	target.arriving = append(target.arriving, valueFlow{other: source, place: place, kind: kind})
}

func (reader *groupReader) copied(source, target *valueGroup) {
	reader.flow(source, target, copiedFlow, nil)
}

func (reader *groupReader) partOf(source, target *valueGroup) {
	reader.flow(source, target, partFlow, nil)
}

func (reader *groupReader) stored(value, container *valueGroup, place *shimast.Node) {
	reader.flow(value, container, storedFlow, place)
}

// captured stores a value in a function that captures it.
func (reader *groupReader) captured(value, function *valueGroup, place *shimast.Node) {
	reader.flow(value, function, capturedFlow, place)
}

// readFrom is the way of a part that an expression or a name reads.
func (reader *groupReader) readFrom(object, part *valueGroup, node *shimast.Node) {
	if reader.analyzer.carries(node) {
		reader.partOf(object, part)
	} else {
		reader.flow(object, part, functionFlow, nil)
	}
}

// either is the group of a value that is one of others.
func (reader *groupReader) either(others ...*valueGroup) *valueGroup {
	group := newValueGroup()
	for _, other := range others {
		joinGroups(group, other)
		reader.copied(other, group)
	}

	return group
}

// lost records that a value is not proven to be let go: place holds it after
// the call.
func (group *valueGroup) lost(place *keptPlace) {
	if group != nil && !slices.Contains(group.keepers, place) {
		group.keepers = append(group.keepers, place)
	}
}

// unproven is a place at which the analysis loses sight of a value.
func (*groupReader) unproven(node *shimast.Node) *keptPlace {
	return &keptPlace{file: sourceFileOf(node), node: node, unproven: true, elsewhere: false}
}

// heldAt is a place that holds a value after the call.
func (*groupReader) heldAt(node *shimast.Node) *keptPlace {
	return &keptPlace{file: sourceFileOf(node), node: node, unproven: false, elsewhere: false}
}

// valueFate is what the ways of a value inside a function show of it.
type valueFate struct {
	// awaited is the first await after which the function can still reach it.
	awaited *shimast.Node
	// keepers are the places that hold it after the call.
	keepers  []*keptPlace
	returned bool
	thrown   bool
	// enclosed is set when the result holds a function that captured it.
	enclosed bool
}

// followedPlace is a place a value was followed to, and whether a function that
// captured the value got it there.
type followedPlace struct {
	place    *valueGroup
	enclosed bool
}

// remains reports whether an object of a place is there after the call
// without the value that is asked for: it comes from outside the function, or
// is another argument.
func (reader *groupReader) remains(place *valueGroup) bool {
	return place == reader.outside || place.unknown || slices.Contains(reader.entered(), place)
}

// fateOf follows the value of the receiver or of a parameter to every place it
// can get to. A value stored in an object is stored in every object that can be
// the same one, or that the object can be a part of.
func (reader *groupReader) fateOf(entry *valueGroup) valueFate {
	fate := valueFate{keepers: nil, awaited: nil, returned: false, thrown: false, enclosed: false}
	search := newWorkList(followedPlace{place: entry, enclosed: false})

	search.each(func(current followedPlace) {
		fate.passes(current)

		for _, way := range current.place.leaving {
			next := followedPlace{place: way.other, enclosed: current.enclosed || way.kind.encloses()}
			reader.goes(way, next, search)

			if way.kind.stores() {
				fate.keepers = append(fate.keepers, reader.keepersOn(way, entry)...)
			}
		}
	})

	return fate
}

// goes follows a value one way: a stored one into every object it can be
// stored in, and a function only when it captured the value.
func (reader *groupReader) goes(way valueFlow, next followedPlace, search *workList[followedPlace]) {
	if !way.kind.stores() {
		if way.kind != functionFlow || next.enclosed {
			search.add(next)
		}

		return
	}

	for _, container := range reader.objectsOf(next.place) {
		if container != reader.outside {
			search.add(followedPlace{place: container, enclosed: next.enclosed})
		}
	}
}

// keepersOn are the places after the call that one way stores the value of an
// entry in.
func (reader *groupReader) keepersOn(way valueFlow, entry *valueGroup) []*keptPlace {
	var keepers []*keptPlace

	for _, container := range reader.objectsOf(way.other) {
		if container != entry && reader.remains(container) {
			keepers = append(keepers, reader.heldAt(way.place))
		}
	}

	return keepers
}

// passes records what one place on the way of a value does with it.
func (fate *valueFate) passes(followed followedPlace) {
	place := followed.place
	fate.enclosed = fate.enclosed || place.givenBack && followed.enclosed
	fate.keepers = append(fate.keepers, place.keepers...)
	fate.returned = fate.returned || place.givenBack
	fate.thrown = fate.thrown || place.thrown

	if place.usedAfter != nil && (fate.awaited == nil || comesBefore(place.usedAfter, fate.awaited)) {
		fate.awaited = place.usedAfter
	}
}

// containedPlace is a place reached backwards from a container. inside is set
// when the container is a part of the object of the place: then what is stored
// in the object can be the container, too.
type containedPlace struct {
	place  *valueGroup
	inside bool
}

// objectsOf are the places whose object can be that of a container, or have it
// as a part.
func (reader *groupReader) objectsOf(container *valueGroup) []*valueGroup {
	if known, found := reader.containers[container]; found {
		return known
	}

	search := newWorkList(containedPlace{place: container, inside: false})

	var found []*valueGroup

	search.each(func(current containedPlace) {
		if !slices.Contains(found, current.place) {
			found = append(found, current.place)
		}

		current.addSources(search)

		if current.inside {
			// Another name of the object can have got what is stored in it.
			current.place.addNames(search)
		}
	})

	reader.containers[container] = found

	return found
}

// addSources adds the places a place gets its object from, or an object that
// has it as a part.
func (current containedPlace) addSources(search *workList[containedPlace]) {
	for _, way := range current.place.arriving {
		if !way.kind.stores() || current.inside {
			search.add(containedPlace{place: way.other, inside: current.inside || way.kind.reads()})
		}
	}
}

// addNames adds the places that get the object of a place itself.
func (group *valueGroup) addNames(search *workList[containedPlace]) {
	for _, way := range group.leaving {
		if way.kind == copiedFlow || way.kind == enclosedFlow {
			search.add(containedPlace{place: way.other, inside: true})
		}
	}
}

// usesAfterAwait marks what the function can use after an await of its own:
// that part runs when the call has returned its promise.
func (reader *groupReader) usesAfterAwait(awaits []*shimast.Node) {
	if len(awaits) == settings.EmptyLength {
		return
	}

	var visit func(node *shimast.Node) bool

	visit = func(node *shimast.Node) bool {
		if isTypeNode(node) {
			return false
		}

		if node.Kind == shimast.KindThisKeyword || node.Kind == shimast.KindIdentifier && !isDeclarationName(node) {
			reader.usedAfter(node, awaits)
		}

		return node.ForEachChild(visit)
	}

	reader.scope.Body().ForEachChild(visit)
}

func (reader *groupReader) usedAfter(node *shimast.Node, awaits []*shimast.Node) {
	index := slices.IndexFunc(awaits, func(await *shimast.Node) bool {
		return await.End() <= node.Pos() || shareALoop(await, node)
	})
	if index < settings.FirstElement {
		return
	}

	if group := reader.groupOf(node); group != nil && group != reader.outside && group.usedAfter == nil {
		group.usedAfter = awaits[index]
	}
}

// losesSight handles an expression whose type any hides its object from the
// place that gets it: the analysis does not follow a number, a text or a value
// it knows no place of.
func (reader *groupReader) losesSight(node *shimast.Node, group *valueGroup) {
	current := reader.analyzer.checker.GetTypeAtLocation(node)
	hides := current == nil || current.Flags()&shimchecker.TypeFlagsAny != noFlags ||
		!reader.analyzer.isReferenceType(current) && reader.analyzer.isMisled(node)

	if group != nil && hides && !reader.staysInSight(node) {
		group.lost(reader.unproven(node))
	}
}

// staysInSight reports whether the code around an expression only looks at its
// value, or gives it to a place whose type shows that it can be an object.
func (reader *groupReader) staysInSight(node *shimast.Node) bool {
	placed := outerParent(node)

	if reader.isOnlyRead(node, placed) || isSpreadKind(placed.parent.Kind) {
		return true
	}

	if named := givenOnAs(placed.parent); named != nil {
		return reader.analyzer.isReference(named)
	}

	return reader.expectsObject(node)
}

// isOnlyRead reports whether the code around an expression looks at its value,
// calls it or reads a part of it.
func (reader *groupReader) isOnlyRead(node *shimast.Node, placed placement) bool {
	switch placed.parent.Kind {
	case shimast.KindTypeOfExpression, shimast.KindVoidExpression, shimast.KindExpressionStatement,
		shimast.KindIfStatement, shimast.KindWhileStatement, shimast.KindDoStatement, shimast.KindSwitchStatement,
		shimast.KindCaseClause, shimast.KindPrefixUnaryExpression, shimast.KindPostfixUnaryExpression,
		shimast.KindTemplateSpan, shimast.KindForOfStatement, shimast.KindForInStatement,
		shimast.KindDeleteExpression, shimast.KindPropertyAccessExpression:
		return true
	case shimast.KindElementAccessExpression:
		return placed.parent.Expression() == placed.child || !reader.analyzer.hidesType(node)
	case shimast.KindCallExpression, shimast.KindNewExpression:
		return placed.parent.Expression() == placed.child
	case shimast.KindBinaryExpression:
		return reader.looksAt(placed)
	case shimast.KindConditionalExpression:
		return placed.parent.AsConditionalExpression().Condition == placed.child
	default:
		return false
	}
}

func isSpreadKind(kind shimast.Kind) bool {
	return kind == shimast.KindSpreadElement || kind == shimast.KindSpreadAssignment
}

// givenOnAs is the node whose type the value of an expression has from the
// node around it on, or nil when that node gives it no type of its own.
func givenOnAs(node *shimast.Node) *shimast.Node {
	switch node.Kind {
	case shimast.KindVariableDeclaration:
		if node.Type() == nil && node.Name().Kind == shimast.KindIdentifier {
			return node.Name()
		}

		return nil
	case shimast.KindAsExpression, shimast.KindTypeAssertionExpression, shimast.KindSatisfiesExpression,
		shimast.KindNonNullExpression, shimast.KindAwaitExpression:
		return node
	default:
		return nil
	}
}

// looksAt reports whether an operator only compares or converts an operand, or
// writes it.
func (*groupReader) looksAt(placed placement) bool {
	expression := placed.parent.AsBinaryExpression()
	operator := expression.OperatorToken.Kind

	switch {
	case isAssignmentOperator(operator):
		return expression.Left == placed.child || operator != shimast.KindEqualsToken && !isLogicalAssignment(operator)
	case givesRight(operator):
		return expression.Left == placed.child
	default:
		return !givesEither(operator)
	}
}

// expectsObject reports whether the place an expression is written in declares
// a type that can be an object.
func (reader *groupReader) expectsObject(node *shimast.Node) bool {
	expected := reader.analyzer.checker.GetContextualType(node, noFlags)
	if expected == nil {
		// Reading it from the literal gives an expression of the same type.
		return isListed(outerParent(node).parent)
	}

	return reader.analyzer.isReferenceType(expected)
}

// isListed reports whether a node lists its parts as those of a new object.
func isListed(node *shimast.Node) bool {
	return node.Kind == shimast.KindPropertyAssignment || node.Kind == shimast.KindShorthandPropertyAssignment ||
		node.Kind == shimast.KindArrayLiteralExpression
}
