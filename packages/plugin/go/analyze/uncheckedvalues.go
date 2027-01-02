package analyze

import (
	"slices"
	"strconv"
	"strings"
	"unicode"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// A value can have another type than TypeScript says: one of the type any or unknown that got a type
// without a test, a part of it, and what an index signature gives for a key that is not there. A
// place of the type number, string or boolean relies on its type, also without a condition.

// uncheckedReason says in a message why the type of a value does not count.
const uncheckedReason = " (nothing checks that the value has its type)"

// partsUncheckedReason is uncheckedReason for a part of a value whose type is any.
const partsUncheckedReason = " (nothing checks a part of the value, whose type is any)"

// The marks of the term of a value: nothing checks that it has its type, and an assertion gives such a
// value its type. A value without a term has the marks too.
const (
	uncheckedMark uint32 = 1 << iota
	assertedMark
	// hiddenMark is on what an optional chain gives when the check of a function in it accepts undefined
	// (canHideMissing).
	hiddenMark

	noMark uint32 = 0
)

func (current *value) isUnchecked() bool { return current.term.Mark&uncheckedMark != noFlags }

func (current *value) isAsserted() bool { return current.term.Mark&assertedMark != noFlags }

// isUnchecked reports whether TypeScript knows nothing of an expression that no assertion stands
// around.
func (prover *prover) isUnchecked(node *shimast.Node) bool {
	current := prover.analyzer.checker.GetTypeAtLocation(node)

	return current != nil && current.Flags()&shimchecker.TypeFlagsAnyOrUnknown != noFlags
}

// withChecked marks what an expression gives when nothing checks its type. A variable keeps the mark
// under the type that it declares, and a value loses it where a test shows its type.
func (prover *prover) withChecked(node *shimast.Node, result value) value {
	if (result.isUnchecked() || result.mayBeAbsent()) && prover.isTested(node) {
		result.term.Mark = noMark
		result.absent = nil
	}

	if !result.isKnown() && !result.mayBeAbsent() && prover.isUnchecked(node) {
		result.term.Mark |= uncheckedMark
	}

	return result
}

// isTested reports whether TypeScript knows from a test what type a name or a part has that was
// declared as any or unknown, and that it is there.
func (prover *prover) isTested(node *shimast.Node) bool {
	checker := prover.analyzer.checker

	switch {
	case isMemberAccess(node):
		if !prover.readsUntyped(node) {
			return false
		}
	case node.Kind != shimast.KindIdentifier || !isUntyped(checker.GetTypeOfSymbol(prover.symbolOf(node))):
		return false
	default:
	}

	return !slices.ContainsFunc(typeParts(checker.GetTypeAtLocation(node)), func(part *shimchecker.Type) bool {
		return part.Flags()&(shimchecker.TypeFlagsAnyOrUnknown|shimchecker.TypeFlagsUndefined) != noFlags
	})
}

// readsUntyped reports whether the type of an object says any or unknown about the part that an
// expression reads, or nothing.
func (prover *prover) readsUntyped(node *shimast.Node) bool {
	checker := prover.analyzer.checker

	object := checker.GetTypeAtLocation(node.Expression())
	if isUntyped(object) {
		return true
	}

	if name, known := prover.analyzer.accessedName(node); known {
		if member := checker.GetPropertyOfType(object, name); member != nil {
			return isUntyped(checker.GetTypeOfSymbol(member))
		}
	}

	signatures := shimchecker.Checker_getIndexInfosOfType(checker, object)

	for _, signature := range signatures {
		if !isUntyped(signature.ValueType()) {
			return false
		}
	}

	return len(signatures) > settings.EmptyLength
}

// isUntyped reports whether a type is any or unknown.
func isUntyped(current *shimchecker.Type) bool {
	return current.Flags()&shimchecker.TypeFlagsAnyOrUnknown != noFlags
}

// withAsserted marks the value of an assertion that gives a number, string or boolean type to
// something else.
func (prover *prover) withAsserted(assertion *shimast.Node, result value) value {
	declared, optional := optionalInner(prover.analyzer.shapeOf(assertedType(assertion)))
	if declared.kind == shapeScalar && !result.mayBeAbsent() && prover.lacksSort(declared, result, optional) {
		result.term.Mark |= uncheckedMark
	}

	result.term.Mark &^= assertedMark
	if result.isUnchecked() && !prover.isUnchecked(assertion) {
		result.term.Mark |= assertedMark
	}

	return result
}

// obligateInferred records that a value with an asserted type does not reach a place that has the
// type without writing it, where other functions read it.
func (prover *prover) obligateInferred(name, initializer *shimast.Node, what string, stored value) {
	if !holdsAsserted(stored, map[visitedValue]bool{}) {
		return
	}

	where := prover.inferredPlace(name, initializer, what)
	prover.obligateUnknown(prover.inferredShape(name), where, where.target.what("")+uncheckedReason)
}

// holdsAsserted reports whether a value, or one in a literal, has only the type of an assertion.
func holdsAsserted(stored value, seen map[visitedValue]bool) bool {
	if stored.isAsserted() {
		return true
	}

	return firstVisit(seen, stored) && slices.ContainsFunc(partsOfValue(stored), func(part value) bool {
		return holdsAsserted(part, seen)
	})
}

// obligateUncheckedReceiver records that a value that nothing checks has the type of an assertion,
// when one of its methods gives its parts to a function: list.forEach((price: number) => ...).
func (prover *prover) obligateUncheckedReceiver(call, callee *shimast.Node, receiver value) {
	if !receiver.isAsserted() || callee.Kind != shimast.KindPropertyAccessExpression ||
		!slices.ContainsFunc(call.Arguments(), prover.analyzer.isCallable) {
		return
	}

	object := callee.Expression()
	shown := prover.analyzer.checker.TypeToString(prover.analyzer.checker.GetTypeAtLocation(object))
	prover.obligateUnknown(newShape(shapeUnsupported, shown), assertedPlace(prover.file, object),
		nodeText(prover.file, object)+uncheckedReason)
}

// captured is a variable that the function does not follow: it has the type of an assertion when
// its first value has.
func (prover *prover) captured(read value, symbol *shimast.Symbol, label string) value {
	read = prover.claimedName(read, symbol, label)
	if symbol == nil || symbol.ValueDeclaration() == nil || isModuleVariable(symbol) ||
		symbol.ValueDeclaration().Kind != shimast.KindVariableDeclaration {
		return read
	}

	variable := symbol.ValueDeclaration().AsVariableDeclaration()
	asserted := variable.Type == nil && variable.Initializer != nil && outerAssertion(variable.Initializer) != nil &&
		prover.isUnchecked(skipOuter(variable.Initializer)) && !prover.isUnchecked(variable.Initializer)

	if !asserted {
		return read
	}

	return prover.doubted(read, label)
}

// doubtNames doubts the names that a pattern takes out of a value that nothing checks.
func (prover *prover) doubtNames(pattern *shimast.Node) {
	for _, element := range pattern.Elements() {
		name := element.Name()

		switch {
		case name == nil:
		case isPattern(name):
			prover.doubtNames(name)
		default:
			if symbol := prover.symbolOf(name); symbol != nil {
				prover.state.set(symbol, prover.doubted(prover.state.at(symbol), name.Text()))
			}
		}
	}
}

// partRead is a part of an object that the prover does not know: nobody knows whether it is there
// when nothing checks the object, or when an index signature gives it.
func (prover *prover) partRead(node *shimast.Node, object value, label string) value {
	if object.isUnchecked() {
		return prover.doubted(prover.opaqueOf(node, label), label)
	}

	return prover.partUnderKey(node, label)
}

// partUnderKey is a part of an object whose type may not name it.
func (prover *prover) partUnderKey(node *shimast.Node, label string) value {
	if node != nil && isPatternTarget(node) {
		return prover.maybeLeftOut(node, prover.opaqueOf(node, label), label)
	}

	if node == nil || !isMemberAccess(node) || prover.isNamed(node) && !prover.readsClaimedField(node) {
		return prover.opaqueOf(node, label)
	}

	return prover.readAgain(node, func() value {
		read := prover.opaqueOf(node, label)

		return read.withAbsent(prover.opaqueValue(smt.Boolean, label+absentSuffix+uncheckedReason).term)
	})
}

// doubtedResult is what a method gives back: nothing checks the one of an object that nothing checks.
func (prover *prover) doubtedResult(call *shimast.Node, receiver, result value) value {
	if result.mayBeAbsent() {
		return result
	}

	return prover.doubtedBy(receiver, result, nodeText(prover.file, call))
}

// doubtedBy is a value that comes from another one.
func (prover *prover) doubtedBy(source, read value, label string) value {
	if !source.isUnchecked() {
		return read
	}

	return prover.doubted(read, label)
}

// doubted is a value that comes from one that nothing checks: nobody knows whether it is there.
func (prover *prover) doubted(read value, label string) value {
	read.term.Mark |= uncheckedMark

	return read.withAbsent(prover.opaqueValue(smt.Boolean, label+absentSuffix+uncheckedReason).term)
}

// isNamed reports whether the type of an object names the part that an expression reads, and no index
// signature gives it.
func (prover *prover) isNamed(node *shimast.Node) bool {
	checker := prover.analyzer.checker

	object := checker.GetTypeAtLocation(node.Expression())
	if object == nil || prover.isUnchecked(node) {
		return true
	}

	if name, known := prover.analyzer.accessedName(node); known && checker.GetPropertyOfType(object, name) != nil ||
		prover.analyzer.readsNamed(node, object) {
		return true
	}

	return !slices.ContainsFunc(typeParts(object), func(part *shimchecker.Type) bool {
		return len(shimchecker.Checker_getIndexInfosOfType(checker, part)) > settings.EmptyLength ||
			part.Flags()&shimchecker.TypeFlagsStringLike != noFlags
	})
}

// readsNamed reports whether the type of a key in brackets lists only names that an object has.
func (analyzer *Analyzer) readsNamed(node *shimast.Node, object *shimchecker.Type) bool {
	if node.Kind != shimast.KindElementAccessExpression {
		return false
	}

	key := node.AsElementAccessExpression().ArgumentExpression

	return outerAssertion(key) == nil &&
		all(analyzer.unionParts(analyzer.checker.GetTypeAtLocation(key)), func(part *shimchecker.Type) bool {
			return part.Flags()&shimchecker.TypeFlagsStringOrNumberLiteral != noFlags &&
				analyzer.checker.GetPropertyOfType(object, shimchecker.GetPropertyNameFromType(part)) != nil
		})
}

// obligateTypedCallee records that the type of what a call runs says what it asks for. TypeScript takes
// every argument for a callee of the type any or Function.
func (prover *prover) obligateTypedCallee(call, callee *shimast.Node) {
	checker := prover.analyzer.checker

	current := checker.GetTypeAtLocation(callee)
	if current == nil || callee.Kind == shimast.KindImportKeyword || isElementOfThePage(call) ||
		!isUntyped(current) && slices.ContainsFunc(typeParts(current), func(part *shimchecker.Type) bool {
			return slices.ContainsFunc([]shimchecker.SignatureKind{
				shimchecker.SignatureKindCall, shimchecker.SignatureKindConstruct,
			}, func(kind shimchecker.SignatureKind) bool {
				return len(shimchecker.Checker_getSignaturesOfType(checker, part, kind)) > settings.EmptyLength
			})
		}) {
		return
	}

	text := nodeText(prover.file, callee)
	where := prover.inferredPlace(callee, call, "arguments of ")
	prover.obligateUnknown(newShape(shapeUnsupported, checker.TypeToString(current)), where,
		"what "+text+" asks for (its type does not say it)")
}

// isElementOfThePage reports whether an element names no function: <div>. A name that begins with a
// small letter is one of these (https://www.typescriptlang.org/docs/handbook/jsx.html).
func isElementOfThePage(call *shimast.Node) bool {
	return isOpening(call) && call.TagName().Kind != shimast.KindPropertyAccessExpression &&
		strings.IndexFunc(nodeText(sourceFileOf(call), call.TagName()), unicode.IsLower) == settings.FirstElement
}

// obligatePlain records that a value has the type of its place, which has no condition.
func (prover *prover) obligatePlain(declared *shape, stored value, where place) {
	switch {
	case prover.lacksType(declared, stored, where):
		prover.obligateUnknown(declared, where, where.target.what(where.path)+uncheckedReason)
	case declared.kind == shapeObject && stored.object != nil && stored.object.isLiteral:
		for _, declaredField := range declared.fields {
			prover.obligatePlainField(declaredField, stored.object, where)
		}
	case stored.array != nil && stored.array.snapshot.literal:
		prover.obligatePlainList(declared, prover.snapshotOf(stored.array).parts, where)
	default:
	}
}

// obligatePlainList is obligatePlain for a list or a tuple that an array literal writes.
func (prover *prover) obligatePlainList(declared *shape, parts []arrayPart, where place) {
	switch declared.kind {
	case shapeArray:
		prover.obligatePlainElements(declared.element(), parts, where)
	case shapeTuple:
		prover.obligatePlainPositions(declared, parts, where)
	default:
	}
}

// obligatePlainElements is obligatePlain for the elements that an array literal writes.
func (prover *prover) obligatePlainElements(element *shape, parts []arrayPart, where place) {
	for _, part := range parts {
		if part.spread == nil {
			prover.obligateParts(element, part.value, where.at(anyElementPath, nil, false))
		}
	}
}

// obligatePlainPositions is obligatePlainElements for the positions of a tuple.
func (prover *prover) obligatePlainPositions(declared *shape, parts []arrayPart, where place) {
	for index, part := range parts {
		if part.spread != nil || index >= len(declared.members) {
			return
		}

		prover.obligateParts(declared.members[index], part.value, where.at("["+strconv.Itoa(index)+"]", nil, false))
	}
}

// obligatePlainAdded is obligatePlain for what a method puts into a list or a collection.
func (prover *prover) obligatePlainAdded(element *shape, added value, where place) {
	if isSpread(where.node) {
		list := arrayShape(element)
		if prover.analyzer.hidesAny(list, where.node) {
			prover.obligateNoAny(list, where)
		} else {
			prover.obligatePlain(list, prover.spreadOr(where.node, added), where)
		}

		return
	}

	prover.obligateParts(element, added, where)
	prover.obligateNoAny(element, where)
}

// partsSpread are the expressions whose elements an array literal takes.
func partsSpread(list *shimast.Node) []*shimast.Node {
	if list.Kind != shimast.KindArrayLiteralExpression {
		return nil
	}

	spread := []*shimast.Node(nil)

	for _, element := range list.Elements() {
		if isSpread(element) {
			spread = append(spread, element.Expression())
		}
	}

	return spread
}

// obligatePlainField is obligatePlain for a field of an object literal.
func (prover *prover) obligatePlainField(declaredField *field, object *objectValue, where place) {
	if !object.isLiteral || prover.analyzer.hasConditions(declaredField.shape) {
		return
	}

	prover.obligateParts(declaredField.shape, literalField(object, declaredField.name),
		where.at("."+declaredField.name, nil, declaredField.optional))
}

// lacksType reports whether nothing shows that a value has the type of its place.
func (prover *prover) lacksType(declared *shape, stored value, where place) bool {
	switch declared.kind {
	case shapeScalar:
		return prover.lacksSort(declared, stored, where.optional)
	case shapeObject:
		return !stored.isKnown() && stored.isUnchecked()
	case shapeNever, shapeFunction:
		return false
	case shapeNonPrimitive:
		return stored.isUnchecked() && !prover.makesObject(stored.source)
	default:
		return stored.isUnchecked() && prover.analyzer.asksForType(declared, where.node)
	}
}

// makesObject reports whether an expression is a call of Object.create or Object.fromEntries, which give
// a new object under the type any.
func (prover *prover) makesObject(source *shimast.Node) bool {
	if source == nil {
		return false
	}

	call := skipOuter(source)
	if call.Kind != shimast.KindCallExpression || !prover.analyzer.callsStandardLibrary(call) {
		return false
	}

	function := standardFunctionOf(prover.analyzer.checker.GetResolvedSignature(call).Declaration())

	return function.owner == objectConstructor &&
		slices.Contains([]string{createMethod, fromEntriesMethod}, function.name)
}

// lacksSort reports whether an expression that the prover does not analyse can give something else
// than the number, string or boolean of its place.
func (prover *prover) lacksSort(declared *shape, stored value, optional bool) bool {
	if stored.isUnchecked() {
		return true
	}

	if stored.isScalar() {
		return stored.term.Sort != sortOfPrimitive(declared.contract.Primitive)
	}

	if stored.source == nil {
		return false
	}

	given := prover.analyzer.checker.GetTypeAtLocation(skipOuter(stored.source))

	return given != nil && !prover.analyzer.hasSort(given, sortOfPrimitive(declared.contract.Primitive), optional)
}

// hasSort reports whether every value of a type is of a sort, or undefined where that is allowed.
func (analyzer *Analyzer) hasSort(current *shimchecker.Type, wanted smt.Sort, optional bool) bool {
	flags := current.Flags()

	switch {
	case flags&shimchecker.TypeFlagsInstantiable != noFlags:
		constraint := analyzer.checker.GetBaseConstraintOfType(current)

		return constraint != nil && constraint != current && analyzer.hasSort(constraint, wanted, optional)
	case flags&shimchecker.TypeFlagsUnion != noFlags:
		return all(current.Types(), func(part *shimchecker.Type) bool {
			return analyzer.hasSort(part, wanted, optional)
		})
	case flags&shimchecker.TypeFlagsIntersection != noFlags:
		return slices.ContainsFunc(current.Types(), func(part *shimchecker.Type) bool {
			return analyzer.hasSort(part, wanted, optional)
		})
	case flags&(shimchecker.TypeFlagsUndefined|shimchecker.TypeFlagsVoid) != noFlags:
		return optional
	default:
		sort, found := sortOf(current)

		return found && sort == wanted || flags&shimchecker.TypeFlagsNever != noFlags
	}
}
