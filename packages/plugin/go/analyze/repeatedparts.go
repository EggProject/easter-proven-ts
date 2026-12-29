package analyze

import (
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/diagnostic"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// A new value can hold one object twice: { rough: item, exact: item }. Whoever
// gets it reaches the object through two fields, and that is a mistake when the
// type of one field allows a write that breaks a condition of the type of the
// other one.

// heldPart is a value that a new object or array holds.
type heldPart struct {
	holder *holder
	// at is the expression that put the value there.
	at *shimast.Node
	// path leads from the object to the value, or is wholeValue.
	path partPath
}

// partPath is a list of steps, each of them after a pathSign: the name of a
// field, anyElement or unknownStep.
type partPath string

const (
	pathSign             = "\x00"
	wholeValue  partPath = ""
	anyElement           = "[]"
	unknownStep          = "?"
)

// under is the path of the same value in an object that holds the first one
// under a step.
// The way to a value that is deep inside is not followed: an object that a loop
// puts into a new one around it again and again has a longer way every time.
func (path partPath) under(step string) partPath {
	if strings.Count(string(path), pathSign) >= settings.MaximumPathSteps {
		return pathSign + unknownStep
	}

	return partPath(pathSign+step) + path
}

// after is the path that is left behind another one, and false when the value
// is no part of what the other path leads to.
func (path partPath) after(read partPath) (partPath, bool) {
	if strings.Contains(string(path), pathSign+unknownStep) || strings.Contains(string(read), pathSign+unknownStep) ||
		read.goesThrough(path) {
		return wholeValue, true
	}

	if path.goesThrough(read) {
		steps := strings.Split(string(path), pathSign)[strings.Count(string(read), pathSign):]

		return partPath(strings.TrimPrefix(strings.Join(steps, pathSign), steps[settings.FirstElement])), true
	}

	return wholeValue, false
}

// writtenPlaces are the paths to the objects that a function can write inside a value, each
// with a placeEnd behind it.
type writtenPlaces string

const (
	placeEnd = "\x01"
	// atItself is a write to a field of the value itself, and anywhere one that can reach
	// every object inside it.
	atItself writtenPlaces = placeEnd
	anywhere writtenPlaces = pathSign + unknownStep + placeEnd
)

func (places writtenPlaces) paths() []partPath {
	written := strings.Split(strings.TrimSuffix(string(places), placeEnd), placeEnd)
	paths := make([]partPath, len(written))

	for index, path := range written {
		paths[index] = partPath(path)
	}

	return paths
}

// joined are the places of both, in one order. Too many of them count as every place, which
// no further one changes: the effects of functions that call each other may only grow.
func (places writtenPlaces) joined(other writtenPlaces) writtenPlaces {
	switch {
	case places == other || other == "":
		return places
	case places == "":
		return other
	}

	paths := append(places.paths(), other.paths()...)
	slices.Sort(paths)
	paths = slices.Compact(paths)

	if len(paths) > settings.MaximumWrittenPlaces || slices.Contains(paths, partPath(pathSign+unknownStep)) {
		return anywhere
	}

	result := writtenPlaces("")
	for _, path := range paths {
		result += writtenPlaces(path) + atItself
	}

	return result
}

// under are the places in a value that holds this one at a path.
func (places writtenPlaces) under(outer partPath) writtenPlaces {
	if places == "" || outer == wholeValue {
		return places
	}

	result := writtenPlaces("")

	for _, path := range places.paths() {
		inner := outer + path
		if strings.Count(string(inner), pathSign) > settings.MaximumPathSteps {
			return anywhere
		}

		result = result.joined(writtenPlaces(inner) + atItself)
	}

	return result
}

// reaches reports whether an object written at a path can be a part, or be inside it.
func (path partPath) reaches(part partPath) bool {
	return strings.Contains(string(path+part), pathSign+unknownStep) || path.goesThrough(part)
}

// goesThrough reports whether a path can begin with another one. An element by its number
// can be any element.
func (path partPath) goesThrough(outer partPath) bool {
	steps, begin := strings.Split(string(path), pathSign), strings.Split(string(outer), pathSign)

	return len(steps) >= len(begin) && !slices.ContainsFunc(begin, func(step string) bool {
		own := steps[settings.FirstElement]
		steps = steps[singleArgument:]

		return own != step && (own != anyElement || !isNumbered(step)) && (step != anyElement || !isNumbered(own))
	})
}

// inElements are the places in one element of a list that holds this one.
func (places writtenPlaces) inElements() writtenPlaces {
	result := writtenPlaces("")
	if places == "" {
		return result
	}

	for _, path := range places.paths() {
		if strings.Contains(string(path), pathSign+unknownStep) {
			return anywhere
		}

		if inner, found := path.after(wholeValue.under(anyElement)); found {
			result = result.joined(writtenPlaces(inner) + atItself)
		}
	}

	return result
}

// partsOf are the values an expression gives, with the way to each of them in
// what it gives. Each part is there once, in its first place: the two sides of a
// condition can give the same one, and so twice as many at every step.
func (walker *ownershipWalker) partsOf(expression *shimast.Node) []heldPart {
	found := map[heldPart]bool{}

	return slices.DeleteFunc(walker.everyPartOf(expression), func(part heldPart) bool {
		repeated := found[part]
		found[part] = true

		return repeated
	})
}

// everyPartOf is partsOf where a part can be there twice.
func (walker *ownershipWalker) everyPartOf(expression *shimast.Node) []heldPart {
	expression = skipOuter(expression)

	switch expression.Kind {
	case shimast.KindObjectLiteralExpression:
		return walker.partsOfProperties(expression.Properties())
	case shimast.KindArrayLiteralExpression:
		return walker.partsOfElements(expression.Elements())
	case shimast.KindConditionalExpression:
		conditional := expression.AsConditionalExpression()

		return slices.Concat(walker.partsOf(conditional.WhenTrue), walker.partsOf(conditional.WhenFalse))
	case shimast.KindBinaryExpression:
		switch binary := expression.AsBinaryExpression(); {
		case givesEither(binary.OperatorToken.Kind):
			return slices.Concat(walker.partsOf(binary.Left), walker.partsOf(binary.Right))
		case givesRight(binary.OperatorToken.Kind):
			return walker.partsOf(binary.Right)
		default:
			return nil
		}
	case shimast.KindIdentifier, shimast.KindPropertyAccessExpression, shimast.KindElementAccessExpression:
		return walker.partsOfPlace(expression)
	default:
		return wholeParts(walker.holdersOf(expression), expression)
	}
}

// wholeParts are values of which nothing more is known than that an expression
// gives them.
func wholeParts(holders []*holder, at *shimast.Node) []heldPart {
	parts := make([]heldPart, settings.EmptyLength, len(holders))
	for _, current := range holders {
		parts = append(parts, heldPart{holder: current, at: at, path: wholeValue})
	}

	return parts
}

func (walker *ownershipWalker) partsOfProperties(properties []*shimast.Node) []heldPart {
	var parts []heldPart

	for index, property := range properties {
		switch property.Kind {
		case shimast.KindPropertyAssignment:
			parts = append(parts, partsUnder(stepOfName(property), walker.partsOf(property.Initializer()))...)
		case shimast.KindShorthandPropertyAssignment:
			if walker.analyzer.isReference(property.Name()) {
				parts = append(parts, partsUnder(stepOfName(property), walker.partsOf(property.Name()))...)
			}
		case shimast.KindSpreadAssignment:
			parts = append(parts, walker.partsOfSpread(property, walker.spreadHolders(
				property, properties[index+singleArgument:]))...)
		default:
		}
	}

	return parts
}

func (walker *ownershipWalker) partsOfElements(elements []*shimast.Node) []heldPart {
	var parts []heldPart

	for _, element := range elements {
		if element.Kind == shimast.KindSpreadElement {
			parts = append(parts, walker.partsOfSpread(element, walker.spreadHolders(element, nil))...)
		} else {
			parts = append(parts, partsUnder(anyElement, walker.partsOf(element))...)
		}
	}

	return parts
}

// partsOfSpread are the values a spread leaves in the new object, which has them
// where the old one has them.
func (walker *ownershipWalker) partsOfSpread(spread *shimast.Node, left []*holder) []heldPart {
	return slices.DeleteFunc(walker.partsOf(spread.Expression()), func(part heldPart) bool {
		return !slices.Contains(left, part.holder)
	})
}

func partsUnder(step string, parts []heldPart) []heldPart {
	for index := range parts {
		parts[index].path = parts[index].path.under(step)
	}

	return parts
}

// stepOfName is the step to the value of a property.
func stepOfName(property *shimast.Node) string {
	if name := nameOfMember(property); name != "" {
		return name
	}

	return unknownStep
}

// partsOfPlace are the values a name or a member gives: what was put into the
// variable, as far as the member can lead to it, and the holders of which that
// is not known.
func (walker *ownershipWalker) partsOfPlace(place *shimast.Node) []heldPart {
	name, read := walker.pathTo(place)

	known := map[*holder]bool{}

	var parts []heldPart

	if name != nil {
		for _, part := range walker.state.parts.at(walker.symbolOf(name)).elements {
			known[part.holder] = true

			if path, found := part.path.after(read); found {
				parts = append(parts, heldPart{holder: part.holder, at: part.at, path: path})
			}
		}
	}

	return append(parts, slices.DeleteFunc(wholeParts(walker.holdersOf(place), place), func(part heldPart) bool {
		return known[part.holder]
	})...)
}

// pathTo is the variable that a member is read from, and the way from its value
// to the member; nil when the object is no variable.
func (walker *ownershipWalker) pathTo(place *shimast.Node) (*shimast.Node, partPath) {
	place = skipOuter(place)
	if place.Kind == shimast.KindIdentifier {
		return place, wholeValue
	}

	if !isMemberAccess(place) {
		return nil, wholeValue
	}

	name, path := walker.pathTo(place.Expression())

	return name, path + wholeValue.under(walker.stepOfAccess(place))
}

// stepOfAccess is the step from an object to the member an expression names.
func (walker *ownershipWalker) stepOfAccess(member *shimast.Node) string {
	if walker.analyzer.isArrayLikeNode(member.Expression()) {
		return anyElement
	}

	name, known := walker.analyzer.accessedName(member)
	if !known || walker.analyzer.canBeGetter(member, name) {
		return unknownStep
	}

	return name
}

// holdsParts records what a variable holds that gets the value of an expression.
func (walker *ownershipWalker) holdsParts(name, value *shimast.Node) {
	if walker.summary != nil || name.Kind != shimast.KindIdentifier {
		return
	}

	walker.state.parts.remove(walker.symbolOf(name))

	if value == nil {
		return
	}

	parts := slices.DeleteFunc(walker.partsOf(value), func(part heldPart) bool { return part.path == wholeValue })
	if len(parts) > settings.EmptyLength {
		walker.state.parts.set(walker.symbolOf(name), listOf(parts))
	}
}

// storesParts records what a variable holds from now on because a value was
// stored in it, or in a member of it. The way to it is not known for the other
// names of the container.
func (walker *ownershipWalker) storesParts(container, value *shimast.Node, containers []*holder) {
	name, path := walker.pathTo(container)
	written := walker.variableOf(name)
	step := walker.stepOfStore(container)

	for symbol, holders := range walker.state.holders.entries() {
		switch {
		case symbol == written:
			walker.addPartsOf(value, symbol, func(within partPath) partPath { return path + within.under(step) })
		case sharesHolder(holders.elements, containers):
			walker.addPartsOf(value, symbol, func(partPath) partPath { return wholeValue.under(unknownStep) })
		default:
		}
	}
}

// variableOf is the variable that pathTo found, or nil.
func (walker *ownershipWalker) variableOf(name *shimast.Node) *shimast.Symbol {
	if name == nil {
		return nil
	}

	return walker.symbolOf(name)
}

// addPartsOf records that a variable holds the parts of a value, each under
// the path that placed gives for it. A variable is no part of itself.
func (walker *ownershipWalker) addPartsOf(
	value *shimast.Node, symbol *shimast.Symbol, placed func(within partPath) partPath,
) {
	for _, part := range walker.partsOf(value) {
		if part.holder.ofBinding().symbol != symbol {
			part.path = placed(part.path)
			addTo(walker.state.parts, symbol, part)
		}
	}
}

// stepOfStore is the step from a container to the value that the code around
// it stores there.
func (walker *ownershipWalker) stepOfStore(container *shimast.Node) string {
	if walker.analyzer.isArrayLikeNode(container) {
		return anyElement
	}

	if member := outerParent(container).parent; isMemberAccess(member) && isWritten(member) {
		return walker.stepOfAccess(member)
	}

	return unknownStep
}

// replaceParts puts another holder in the place of one.
func (state *ownershipState) replaceParts(old, replacement *holder) {
	for symbol, parts := range state.parts.entries() {
		if slices.ContainsFunc(parts.elements, func(part heldPart) bool { return part.holder == old }) {
			state.parts.set(symbol, listOf(partsOf(parts.elements, old, replacement)))
		}
	}
}

// partsOf are parts in which another holder stands in the place of one.
func partsOf(parts []heldPart, old, replacement *holder) []heldPart {
	replaced := slices.Clone(parts)
	for index := range replaced {
		if replaced[index].holder == old {
			replaced[index].holder = replacement
		}
	}

	return replaced
}

// reportRepeated reports a value that holds one object in two parts whose types
// do not fit each other.
func (walker *ownershipWalker) reportRepeated(current *holder, parts []heldPart, place placedValue) {
	if walker.reported[place.at] {
		return
	}

	parts = slices.DeleteFunc(slices.Clone(parts), func(part heldPart) bool { return part.holder != current })

	for index, first := range parts {
		for _, second := range parts[index+singleArgument:] {
			if !walker.breaksRepeated(first, second, place) {
				continue
			}

			walker.reported[place.at] = true
			walker.report(place.at, diagnostic.SecondHolder,
				nodeText(walker.file, place.at)+" goes into "+place.into+", and holds one object twice, as "+
					nodeText(walker.file, first.at)+" and as "+nodeText(walker.file, second.at)+
					": the type of one of them allows a write that breaks a condition of the other",
				"give one of them a new object with the same fields")

			return
		}
	}
}

// writesPart reports whether the function that gets a value can write one part of it in a
// way that breaks a condition of the other one. Without places the value goes where every
// later write counts.
func (walker *ownershipWalker) writesPart(part, other heldPart, place placedValue) bool {
	if place.written == "" || place.declared == nil {
		return true
	}

	analyzer := walker.analyzer

	return slices.ContainsFunc(place.written.paths(), func(path partPath) bool { return path.reaches(part.path) }) &&
		!analyzer.keepsConditionsOf(part.holder.shownType(), analyzer.typeUnder(place.declared, part.path),
			analyzer.typeUnder(place.declared, other.path))
}

// breaksRepeated reports whether two parts of a value that goes into a place can not
// hold one object. Two members read from one object whose own types do not fit
// each other are no such object: whoever made it was asked to keep them apart.
func (walker *ownershipWalker) breaksRepeated(first, second heldPart, place placedValue) bool {
	if first.at == second.at || areAlternatives(first.at, second.at) ||
		!walker.writesPart(first, second, place) && !walker.writesPart(second, first, place) {
		return false
	}

	analyzer, declared := walker.analyzer, place.declared
	if walker.canStandAt(analyzer.typeUnder(declared, first.path), analyzer.typeUnder(declared, second.path),
		first.holder, first.at, second.at) {
		return false
	}

	firstRead, secondRead := walker.readFrom(first.at), walker.readFrom(second.at)

	return firstRead == nil || secondRead == nil || analyzer.canShare(firstRead, secondRead, nil)
}

// readFrom is the type a member has in the object it is read from, or nil for
// what is no member.
func (walker *ownershipWalker) readFrom(value *shimast.Node) *shape {
	value = skipOuter(value)
	if isMemberAccess(value) {
		return walker.analyzer.writtenType(value)
	}

	if value.Kind != shimast.KindIdentifier {
		return nil
	}

	symbol := walker.symbolOf(value)
	if symbol == nil || symbol.ValueDeclaration() == nil ||
		symbol.ValueDeclaration().Kind != shimast.KindBindingElement {
		return nil
	}

	return walker.analyzer.writtenType(value)
}

// typeUnder is the type of the part of a value of type declared that a path
// leads to. It is the whole type when the type does not show the part: any
// place in it can be the one.
func (analyzer *Analyzer) typeUnder(declared *shape, path partPath) *shape {
	current := declared

	for rest := string(path); rest != ""; {
		var step string

		step, rest, _ = strings.Cut(rest, pathSign)
		if step == "" {
			continue
		}

		if current = analyzer.partUnder(current, step); current == nil {
			return declared
		}
	}

	return current
}

func (analyzer *Analyzer) partUnder(declared *shape, step string) *shape {
	if declared == nil {
		return nil
	}

	inner, _ := optionalInner(declared)

	if step == anyElement {
		return analyzer.elementType(inner)
	}

	if found, isField := inner.field(step); isField {
		return found.shape
	}

	return inner.indexed
}

// areAlternatives reports whether a condition gives only one of two
// expressions.
func areAlternatives(first, second *shimast.Node) bool {
	around := first.Parent
	for around != nil && !within(second, around) {
		around = around.Parent
	}

	if around == nil || around.Kind != shimast.KindConditionalExpression {
		return false
	}

	branches := around.AsConditionalExpression()

	return within(first, branches.WhenTrue) && within(second, branches.WhenFalse) ||
		within(first, branches.WhenFalse) && within(second, branches.WhenTrue)
}
