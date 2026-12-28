package analyze

import (
	"slices"
	"strconv"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// A recursion over a text or a list ends when each call gets a shorter one. The methods of
// ECMAScript that give a part say how long it is at most, and when it is shorter. No upper
// bound of a length is needed for that: slice(1) of a list with an element leaves this
// element out, however long the list is.

// Methods of a text that give a part of it and that have no model of their own.
const (
	substringMethod = "substring"
	trimStartMethod = "trimStart"
	trimEndMethod   = "trimEnd"
	// lastIndexOfMethod gives a place in a text, as indexOf does.
	lastIndexOfMethod = "lastIndexOf"
	// partLengthLabel ends the text of a hypothesis about the length of a part.
	partLengthLabel = "(...): the length of a part"
)

// notedSizes are what a prover keeps about the sizes of texts and lists in code that can run
// itself again.
type notedSizes struct {
	// partLengths are the lengths that new lists had when a variable got them.
	partLengths map[*shimast.Symbol]smt.Term
	// resultLengths are the lengths of the new lists that calls gave: nothing has a name for
	// such a list while the call that gets it evaluates its other arguments.
	resultLengths map[*shimast.Node]smt.Term
	// taken says for a call that takes an element out of a list when it gives undefined, and
	// takenNames the same for the names that got such an element (absenceOf).
	taken      map[*shimast.Node]smt.Term
	takenNames map[*shimast.Symbol]smt.Term
	// spreadSizes are the sizes of the lists that calls spread, and boundValues the values that
	// bind gets.
	spreadSizes map[*shimast.Node]sizedValue
	boundValues map[*shimast.Node]value
}

func newNotedSizes() *notedSizes {
	return &notedSizes{
		partLengths: map[*shimast.Symbol]smt.Term{}, resultLengths: map[*shimast.Node]smt.Term{},
		taken:      map[*shimast.Node]smt.Term{},
		takenNames: map[*shimast.Symbol]smt.Term{}, spreadSizes: map[*shimast.Node]sizedValue{},
		boundValues: map[*shimast.Node]value{},
	}
}

// partSource is a text or a list as it is when a method that gives a part of it, or takes
// an element from it, is called.
type partSource struct {
	callee    *shimast.Node
	list      *arrayHandle
	arguments []value
	method    string
	size      partSize
	// holdsNull says that an element of the list can be null, which is no value either.
	holdsNull bool
}

// partSize is the length of a list, or a text.
type partSize struct {
	term smt.Term
}

// isShorterThan says that something is shorter than another one of its kind.
func (size partSize) isShorterThan(other partSize) smt.Term {
	if size.term.Sort == smt.String {
		return smt.IsShorter(size.term, other.term)
	}

	return smt.Compare(settings.LessThan, size.term, other.term)
}

// isAtMost says that something is not longer than another one of its kind.
func (size partSize) isAtMost(other partSize) smt.Term {
	if size.term.Sort == smt.String {
		return smt.NotShorter(other.term, size.term)
	}

	return smt.Compare(settings.LessOrEqual, size.term, other.term)
}

// isRecursive reports whether the code that the prover executes can run itself again.
func (prover *prover) isRecursive() bool {
	return prover.code != nil && prover.analyzer.recursion.graph.component(prover.code) != nil
}

// partSourceOf notes the length of what a method is called on, when the method gives a part
// of it or takes an element from it, and nil for every other call.
func (prover *prover) partSourceOf(node, callee *shimast.Node, receiver value, arguments []value) *partSource {
	if !prover.isRecursive() || !prover.runsLibraryMethod(node, callee) || receiver.mayBeAbsent() {
		return nil
	}

	method, _ := prover.analyzer.accessedName(callee)
	source := &partSource{
		callee: callee, list: receiver.array, arguments: arguments, method: method, holdsNull: true,
		size: partSize{term: receiver.term},
	}

	if receiver.isScalar() {
		return prover.textSource(source)
	}

	return prover.listSource(source, receiver)
}

// runsLibraryMethod reports whether a call runs a method of the library with arguments whose
// positions are written.
func (prover *prover) runsLibraryMethod(node, callee *shimast.Node) bool {
	return isMemberAccess(callee) && !slices.ContainsFunc(node.Arguments(), isSpread) &&
		prover.callsStandardLibrary(node) && !prover.analyzer.replacesMethod(callee)
}

// textSource is partSourceOf for a method of a text.
func (prover *prover) textSource(source *partSource) *partSource {
	if source.size.term.Sort != smt.String || !slices.Contains(
		[]string{substringMethod, trimStartMethod, trimEndMethod, indexOfMethod, lastIndexOfMethod}, source.method,
	) {
		return nil
	}

	source.size.term = prover.lengthOfText(
		source.size.term, nodeText(prover.file, source.callee.Expression()),
	)

	return source
}

// listSource is partSourceOf for a method of a list.
func (prover *prover) listSource(source *partSource, receiver value) *partSource {
	list := source.callee.Expression()

	length, isKnown := prover.lengthOfList(list, receiver)
	if !isKnown || !slices.Contains(append(listsOfParts(), popMethod, shiftMethod), source.method) ||
		prover.analyzer.replacedOperationOf(list) != "" {
		return nil
	}

	source.size.term = length
	source.holdsNull = prover.analyzer.holdsNull(prover.analyzer.presentType(skipOuter(list)))

	return source
}

// lengthOfList is the length that a list has at most: what the prover knows about it now,
// and what it had when a variable got it, when the program adds nothing to it afterwards.
func (prover *prover) lengthOfList(node *shimast.Node, list value) (smt.Term, bool) {
	noted, isNoted := prover.notedLength(node)
	if list.array == nil {
		return noted, isNoted
	}

	current := prover.snapshotOf(list.array).length
	if isNoted && current.Text != noted.Text {
		prover.assume(
			[]smt.Term{partSize{term: current}.isAtMost(partSize{term: noted})},
			nodeText(prover.file, node)+".length: nothing is added to the list",
		)
	}

	return current, true
}

// notedLength is the length that a list had when a call gave it, or when a variable got it
// (notePartLength) and the program only reads the list or takes elements out of it.
func (prover *prover) notedLength(node *shimast.Node) (smt.Term, bool) {
	if length, isResult := prover.noted.resultLengths[skipOuter(node)]; isResult {
		return length, true
	}

	symbol := prover.analyzer.variableOf(skipOuter(node))
	if symbol == nil {
		return unknownValue().term, false
	}

	noted, isNoted := prover.noted.partLengths[symbol]

	return noted, isNoted && prover.analyzer.structures.onlyReadsParameter(symbol)
}

// notePartLength keeps the length that a new list has when a variable gets it that nothing
// assigns again, and whether a list had the element that the variable gets. A later call can
// change every list that the prover does not follow.
func (prover *prover) notePartLength(symbol *shimast.Symbol, initializer *shimast.Node, list value) {
	if absent, isTaken := prover.noted.taken[skipOuter(initializer)]; isTaken && isConstant(symbol) {
		prover.noted.takenNames[symbol] = absent
	}

	if !list.isKnown() && prover.isRecursive() && isConstant(symbol) {
		prover.noteElement(symbol, skipOuter(initializer))
	}

	if list.array != nil && prover.isRecursive() && prover.analyzer.holdsNewValue(symbol) &&
		prover.analyzer.replacedOperationOf(initializer) == "" {
		prover.noted.partLengths[symbol] = prover.snapshotOf(list.array).length
	}
}

// noteElement says that a list has an element at a written position when a name is there that
// got it. The name can be undefined all the same, because an element can have no value.
func (prover *prover) noteElement(symbol *shimast.Symbol, access *shimast.Node) {
	if access.Kind != shimast.KindElementAccessExpression ||
		access.AsElementAccessExpression().QuestionDotToken != nil {
		return
	}

	list, index := skipOuter(access.Expression()), skipOuter(access.AsElementAccessExpression().ArgumentExpression)
	if list.Kind != shimast.KindIdentifier || index.Kind != shimast.KindNumericLiteral ||
		!prover.analyzer.isArrayLike(prover.analyzer.presentType(list)) ||
		prover.analyzer.replacedOperationOf(list) != "" {
		return
	}

	position, parseError := strconv.Atoi(index.Text())

	length, isKnown := prover.lengthOfList(list, prover.state.at(prover.symbolOf(list)))
	if parseError != nil || !isKnown {
		return
	}

	absent := prover.freshVariable(smt.Boolean)
	prover.assume(
		[]smt.Term{smt.Or(absent, smt.Compare(settings.GreaterThan, length, smt.Number(float64(position))))},
		nodeText(prover.file, access)+": the list has this element",
	)
	prover.noted.takenNames[symbol] = absent
}

// notePattern compares the list that a pattern takes apart with what the names of the
// pattern get: a name gets undefined behind the end of the list, and the names in front of
// a rest element take the first elements out of it
// (https://tc39.es/ecma262/#sec-runtime-semantics-iteratorbindinginitialization).
func (prover *prover) notePattern(pattern *shimast.Node, length smt.Term, list *shimchecker.Type) {
	holdsNull := prover.analyzer.holdsNull(prover.analyzer.checker.GetTypeAtLocation(pattern))

	for position, element := range pattern.Elements() {
		symbol := prover.namedByPattern(element)
		if symbol != nil && element.AsBindingElement().DotDotDotToken != nil {
			prover.noteRest(symbol, length, position)
		} else if symbol != nil && !holdsNull {
			absent := smt.Not(smt.Compare(settings.GreaterThan, length, smt.Number(float64(position))))
			prover.noteTaken(symbol, element.Name(), prover.orUndefined(absent, list))
		}
	}
}

// orUndefined is when a name has no value that a list gives, which can hold undefined itself.
func (prover *prover) orUndefined(absent smt.Term, list *shimchecker.Type) smt.Term {
	if !prover.analyzer.mayHoldUndefined(list) {
		return absent
	}

	return smt.Or(absent, prover.freshVariable(smt.Boolean))
}

// namedByPattern is the variable of an element of a pattern that gets exactly what the list
// has at its position, and that nothing assigns again, or nil.
func (prover *prover) namedByPattern(element *shimast.Node) *shimast.Symbol {
	name := element.Name()
	if name == nil || name.Kind != shimast.KindIdentifier || element.Initializer() != nil {
		return nil
	}

	symbol := prover.symbolOf(name)
	if symbol == nil || prover.analyzer.structures.getsOtherValues(symbol) {
		return nil
	}

	return symbol
}

// noteRest keeps the length of the list that a rest element gets.
func (prover *prover) noteRest(symbol *shimast.Symbol, length smt.Term, position int) {
	rest, whole := partSize{term: prover.freshVariable(smt.Float)}, partSize{term: length}
	facts := []smt.Term{lengthFact(rest.term), rest.isAtMost(whole)}

	if position > settings.EmptyLength {
		facts = append(facts, implies(whole.isFilled(), rest.isShorterThan(whole)))
	}

	prover.assume([]smt.Term{smt.And(facts...)}, symbol.Name()+".length: the length of the rest of a list")
	prover.noted.partLengths[symbol] = rest.term
}

// noteTaken says when a name has no value.
func (prover *prover) noteTaken(symbol *shimast.Symbol, name *shimast.Node, absent smt.Term) {
	current, isKnown := prover.state.get(symbol)
	if !isKnown {
		current = prover.opaqueOf(name, name.Text()+" (destructured)")
	}

	if current.isKnown() {
		prover.state.set(symbol, current.withAbsent(absent))
	} else {
		prover.noted.takenNames[symbol] = absent
	}
}

// absenceOf says when a name is undefined whose value is not known, because it was taken out
// of a list that can have no element left.
func (prover *prover) absenceOf(node *shimast.Node) (smt.Term, bool) {
	symbol := prover.analyzer.variableOf(skipOuter(node))
	if symbol == nil {
		return smt.BooleanLiteral(false), false
	}

	absent, isTaken := prover.noted.takenNames[symbol]

	return absent, isTaken
}

// comparedWithUndefined evaluates the comparison with undefined of a known value, or of a name
// whose value is not known (absenceOf).
func (prover *prover) comparedWithUndefined(node *shimast.Node, left, right value) (smt.Term, bool) {
	expression := node.AsBinaryExpression()
	if comparison, found := undefinedComparison(expression.OperatorToken.Kind, left, right); found {
		return comparison, true
	}

	name := expression.Left
	if isUndefined(left) {
		name, left, right = expression.Right, right, left
	}

	absent, isTaken := prover.absenceOf(name)
	if !isTaken || left.isKnown() {
		return absent, false
	}

	known := scalarValue(smt.BooleanLiteral(true))

	return undefinedComparison(expression.OperatorToken.Kind, known.withAbsent(absent), right)
}

// isThere is the truth value of a name whose value is not known, when the name is undefined or
// an object (absenceOf).
func (prover *prover) isThere(node *shimast.Node) (smt.Term, bool) {
	absent, isTaken := prover.absenceOf(node)
	if !isTaken {
		return absent, false
	}

	parts := prover.analyzer.unionParts(prover.analyzer.checker.GetTypeAtLocation(skipOuter(node)))

	return smt.Not(absent), all(parts, func(part *shimchecker.Type) bool {
		return part.Flags()&(shimchecker.TypeFlagsObject|shimchecker.TypeFlagsUndefined) != noFlags
	})
}

// notesPattern reports whether a pattern takes a list apart whose length matters for the end
// of a recursion.
func (prover *prover) notesPattern(pattern *shimast.Node) bool {
	if pattern.Kind != shimast.KindArrayBindingPattern || !prover.isRecursive() {
		return false
	}

	current := prover.analyzer.checker.GetTypeAtLocation(pattern)

	return current != nil && prover.analyzer.isArrayLike(current)
}

// declaredPattern notes the lengths behind a pattern of a declaration.
func (prover *prover) declaredPattern(variable *shimast.VariableDeclaration, initial value) {
	if variable.Initializer == nil || !prover.notesPattern(variable.Name()) || initial.mayBeAbsent() ||
		prover.analyzer.replacedOperationOf(variable.Initializer) != "" {
		return
	}

	if length, isKnown := prover.lengthOfList(variable.Initializer, initial); isKnown {
		prover.notePattern(variable.Name(), length, prover.analyzer.presentType(skipOuter(variable.Initializer)))
	}
}

// lengthOfPattern is the length of the list that a parameter with a pattern gets, or a term
// without a text when it is no list. The names of the pattern get their parts of it.
func (prover *prover) lengthOfPattern(parameter *shimast.Node) smt.Term {
	pattern, analyzer := parameter.Name(), prover.analyzer
	replaced := analyzer.searchListReplacements()

	if parameter.Initializer() != nil || parameter.Type() == nil ||
		!prover.notesPattern(pattern) || replaced.changed != "" || replaced.arrays != "" {
		return unknownValue().term
	}

	length := prover.freshVariable(smt.Float)
	prover.assume([]smt.Term{lengthFact(length)}, nodeText(prover.file, pattern)+".length: the length of an array")
	prover.notePattern(pattern, length, analyzer.checker.GetTypeAtLocation(parameter.Type()))

	return length
}

// mayHoldUndefined reports whether an element of a list can be undefined by its type.
func (analyzer *Analyzer) mayHoldUndefined(list *shimchecker.Type) bool {
	return analyzer.mayHold(list, shimchecker.TypeFlagsUndefined|shimchecker.TypeFlagsVoid)
}

// holdsNull reports whether an element of a list can be null by its type.
func (analyzer *Analyzer) holdsNull(list *shimchecker.Type) bool {
	return analyzer.mayHold(list, shimchecker.TypeFlagsNull)
}

// mayHold reports whether an element of a list can have one of these types, which it also can
// when its type does not say what it is, such as unknown and a type parameter.
func (analyzer *Analyzer) mayHold(list *shimchecker.Type, wanted shimchecker.TypeFlags) bool {
	if list == nil || shimchecker.IsTupleType(list) {
		return true
	}

	elements := analyzer.typeArguments(list)

	return len(elements) != singleArgument ||
		slices.ContainsFunc(analyzer.unionParts(elements[settings.FirstElement]), func(part *shimchecker.Type) bool {
			return part.Flags()&wanted != noFlags ||
				part.Flags()&shimchecker.TypeFlagsObject == noFlags && !isPrimitiveType(part)
		})
}

// isMadeHere reports whether a list is one that the language or the library has made in the
// program: its methods are those of the library.
func (analyzer *Analyzer) isMadeHere(list *shimast.Node) bool {
	list = skipOuter(list)
	if analyzer.isPlainList(list) {
		return true
	}

	if symbol := analyzer.variableOf(list); symbol != nil {
		return analyzer.getsListMadeHere(symbol)
	}

	if list.Kind != shimast.KindCallExpression || !analyzer.callsStandardLibrary(list) {
		return false
	}

	method := accessedName(skipOuter(list.Expression()))

	return method != nil && slices.Contains(listsOfParts(), method.Text()) &&
		analyzer.isMadeHere(skipOuter(list.Expression()).Expression())
}

// getsListMadeHere is isMadeHere for the list that a variable has for ever.
func (analyzer *Analyzer) getsListMadeHere(symbol *shimast.Symbol) bool {
	declaration := symbol.ValueDeclaration()
	if declaration == nil || analyzer.structures.getsOtherValues(symbol) {
		return false
	}

	if declaration.Kind == shimast.KindBindingElement {
		return declaration.AsBindingElement().DotDotDotToken != nil &&
			declaration.Parent.Kind == shimast.KindArrayBindingPattern
	}

	return analyzer.holdsNewValue(symbol) && analyzer.isMadeHere(declaration.Initializer())
}

// comparePart is the result of a method that gives a part, when it is known how long the part
// is, or how long the list is from which the method took an element.
func (prover *prover) comparePart(source *partSource, result value) value {
	if source == nil {
		return result
	}

	switch {
	case source.takesElement():
		prover.compareTaken(source)
	case source.method == indexOfMethod || source.method == lastIndexOfMethod:
		prover.noteFound(source, result)
	case result.array != nil:
		length := prover.snapshotOf(result.array).length
		prover.noted.resultLengths[source.callee.Parent] = length
		prover.assumePart(source, length)
	case result.isScalar() && !result.mayBeAbsent() && result.term.Sort == smt.String:
		prover.assumePart(source, prover.lengthOfText(result.term, nodeText(prover.file, source.callee)+"(...)"))
	default:
		// How long the result is, is not known.
	}

	return result
}

// assumePart says how long the part is that a method gave.
func (prover *prover) assumePart(source *partSource, length smt.Term) {
	prover.assume(
		[]smt.Term{source.lengthOfPart(length, source.leavesOut())},
		nodeText(prover.file, source.callee)+partLengthLabel,
	)
}

// compareTaken says how long a list is from which a method took an element.
func (prover *prover) compareTaken(source *partSource) {
	length := prover.snapshotOf(source.list).length
	// A list that nothing can name afterwards has the same length in every epoch.
	if length.Text == source.size.term.Text {
		return
	}

	facts := source.lengthOfPart(length, smt.BooleanLiteral(true))

	// Only an element that was there and was taken out is a value.
	if !source.holdsNull {
		absent := prover.freshVariable(smt.Boolean)
		prover.noted.taken[source.callee.Parent] = absent
		facts = smt.And(facts, smt.Or(absent, partSize{term: length}.isShorterThan(source.size)))
	}

	// Where the call did not run, the list has the length that it had.
	prover.assume(
		[]smt.Term{implies(smt.And(prover.path...), facts)}, nodeText(prover.file, source.callee)+partLengthLabel,
	)
}

// lengthOfPart says that a part is not longer than its source, and shorter when the source
// has something that the method leaves out.
func (source *partSource) lengthOfPart(length, leavesOut smt.Term) smt.Term {
	part := partSize{term: length}

	return smt.And(
		part.isAtMost(source.size),
		implies(smt.And(source.size.isFilled(), leavesOut), part.isShorterThan(source.size)),
	)
}

// noteSlice is comparePart for a slice of a text.
func (prover *prover) noteSlice(call *textCallee, bounds []smt.Term, result value) {
	if !prover.isRecursive() {
		return
	}

	arguments := make([]value, settings.EmptyLength, len(bounds))
	for _, bound := range bounds {
		arguments = append(arguments, scalarValue(bound))
	}

	label := nodeText(prover.file, call.node)
	_ = prover.comparePart(&partSource{
		callee: call.node, list: nil, arguments: arguments, method: sliceMethod, holdsNull: true,
		size: partSize{term: prover.lengthOfText(call.text, label)},
	}, result)
}

// noteFound says that the place where a text finds another one with a letter lies in front of
// its end
// (https://tc39.es/ecma262/multipage/text-processing.html#sec-string.prototype.indexof).
func (prover *prover) noteFound(source *partSource, result value) {
	if len(source.arguments) == settings.EmptyLength || !result.isScalar() || result.mayBeAbsent() ||
		!smt.IsFilledLiteral(source.arguments[settings.FirstArgument].term) {
		return
	}

	label := nodeText(prover.file, source.callee) + "(...)"
	prover.assume([]smt.Term{
		smt.IsSafeInteger(result.term),
		smt.Compare(settings.GreaterOrEqual, result.term, smt.Number(notFound)),
		implies(
			smt.Compare(settings.GreaterOrEqual, result.term, smt.Number(settings.Zero)),
			smt.Compare(settings.LessThan, result.term, source.size.term),
		),
	}, label+": the place of a found text")
}

// takesElement reports whether the method takes an element out of the list itself.
func (source *partSource) takesElement() bool {
	return source.method == popMethod || source.method == shiftMethod
}

// isFilled says that a list has an element, or a text a letter.
func (size partSize) isFilled() smt.Term {
	if size.term.Sort == smt.String {
		return smt.IsNotEmpty(size.term)
	}

	return smt.Compare(settings.GreaterThan, size.term, smt.Number(settings.EmptyLength))
}

// leavesOut says when a method leaves out an element of a list that has one, or a letter of
// such a text
// (https://tc39.es/ecma262/multipage/indexed-collections.html#sec-array.prototype.slice,
// https://tc39.es/ecma262/multipage/text-processing.html#sec-string.prototype.substring).
func (source *partSource) leavesOut() smt.Term {
	switch source.method {
	case sliceMethod:
		return smt.Or(
			source.when(settings.FirstArgument, source.startsBehindFirst),
			source.when(settings.SecondArgument, source.endsBeforeLast),
		)
	case substringMethod:
		// The smaller one of two bounds is the start.
		starts := source.when(settings.FirstArgument, isBehindFirst)
		if len(source.arguments) > settings.SecondArgument {
			starts = smt.And(starts, source.when(settings.SecondArgument, isBehindFirst))
		}

		return starts
	default:
		return smt.BooleanLiteral(false)
	}
}

// when is a condition about an argument that is a number, and false for every other one.
func (source *partSource) when(position int, holds func(argument smt.Term) smt.Term) smt.Term {
	if position >= len(source.arguments) {
		return smt.BooleanLiteral(false)
	}

	argument := source.arguments[position]
	if !argument.isScalar() || argument.term.Sort != smt.Float {
		return smt.BooleanLiteral(false)
	}

	return smt.And(smt.Not(absentTerm(argument)), holds(argument.term))
}

func isBehindFirst(position smt.Term) smt.Term {
	return smt.Compare(settings.GreaterOrEqual, position, smt.Number(firstLength))
}

// startsBehindFirst says that slice begins behind the first element. A start below zero is
// counted from the end, and one that lies in front of the list is the start of the list.
func (source *partSource) startsBehindFirst(start smt.Term) smt.Term {
	return smt.Or(isBehindFirst(start), smt.And(
		smt.Compare(settings.LessOrEqual, start, smt.Number(-firstLength)),
		smt.Compare(settings.GreaterThan, start, smt.Negate(source.size.term)),
	))
}

// endsBeforeLast says that slice ends in front of the last element.
func (source *partSource) endsBeforeLast(end smt.Term) smt.Term {
	return smt.Or(
		smt.Compare(settings.LessOrEqual, end, smt.Number(-firstLength)),
		smt.Compare(settings.LessThan, end, source.size.term),
	)
}
