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
	// charAtMethod gives a part with at most one letter, and atMethod undefined where nothing is.
	charAtMethod = "charAt"
	atMethod     = "at"
	// startsWithMethod and endsWithMethod ask, as includesMethod does, whether a text has another one.
	startsWithMethod = "startsWith"
	endsWithMethod   = "endsWith"
	// elementsBeforeInserted is the number of the arguments of splice in front of those that it
	// puts into the list.
	elementsBeforeInserted = 2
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
	taken      map[*shimast.Node]absence
	takenNames map[*shimast.Symbol]absence
	// spreadSizes are the sizes of the lists that calls spread, and boundValues the values that
	// bind gets.
	spreadSizes map[*shimast.Node]sizedValue
	boundValues map[*shimast.Node]value
	// aboutTexts are the positions of the hypotheses that compare texts (assumeText).
	aboutTexts map[int]bool
	// places are the positions of the hypotheses about the place that a search in a loop finds, each
	// with the text or the list that is searched.
	places map[int]*shimast.Node
}

// absence says when something is undefined. It is asked only where the code asks, because the
// length of a text costs the questions about every loop around it.
type absence func() smt.Term

func isAbsentWhen(absent smt.Term) absence { return func() smt.Term { return absent } }

func newNotedSizes() *notedSizes {
	return &notedSizes{
		partLengths: map[*shimast.Symbol]smt.Term{}, resultLengths: map[*shimast.Node]smt.Term{},
		taken:      map[*shimast.Node]absence{},
		takenNames: map[*shimast.Symbol]absence{}, spreadSizes: map[*shimast.Node]sizedValue{},
		boundValues: map[*shimast.Node]value{}, aboutTexts: map[int]bool{}, places: map[int]*shimast.Node{},
	}
}

// partSource is a text or a list as it is when a method that gives a part of it, or takes
// an element from it, is called.
type partSource struct {
	callee    *shimast.Node
	list      *arrayHandle
	arguments []value
	// written are the expressions of the arguments.
	written []*shimast.Node
	method  string
	size    partSize
	// length is the number that the program reads as the length of the source, as far as it is known.
	length smt.Term
	// holdsNull says that an element of the list can be null, which is no value either.
	holdsNull bool
	isList    bool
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
	isRecursive := prover.isRecursive()
	if !isRecursive && !hasLoop(prover.scope) ||
		!prover.runsLibraryMethod(node, callee) ||
		// Where the call ran, there was a list.
		receiver.mayBeAbsent() && !receiver.isScalar() && callee.Flags&shimast.NodeFlagsOptionalChain != noFlags {
		return nil
	}

	method, _ := prover.analyzer.accessedName(callee)
	source := &partSource{
		callee: callee, list: receiver.array, arguments: arguments, written: node.Arguments(), method: method,
		holdsNull: true,
		isList:    !receiver.isScalar(),
		size:      partSize{term: receiver.term}, length: receiver.term,
	}

	if receiver.isScalar() {
		return prover.textSource(source)
	}

	// A loop knows the lists that it takes elements from in another way (terminationtakings.go).
	if !isRecursive && method != indexOfMethod {
		return nil
	}

	return prover.listSource(source, receiver)
}

// hasLoop reports whether code has a statement that repeats.
func hasLoop(code *shimast.Node) bool {
	return code != nil && contains(code, func(node *shimast.Node) bool {
		return slices.Contains([]shimast.Kind{
			shimast.KindWhileStatement, shimast.KindDoStatement, shimast.KindForStatement,
			shimast.KindForOfStatement, shimast.KindForInStatement,
		}, node.Kind)
	})
}

// runsLibraryMethod reports whether a call runs a method of the library with arguments whose
// positions are written.
func (prover *prover) runsLibraryMethod(node, callee *shimast.Node) bool {
	return isMemberAccess(callee) && !slices.ContainsFunc(node.Arguments(), isSpread) &&
		prover.callsStandardLibrary(node) && !prover.analyzer.replacesMethod(callee)
}

// textSource is partSourceOf for a method of a text.
func (prover *prover) textSource(source *partSource) *partSource {
	if source.size.term.Sort != smt.String || prover.analyzer.searchListReplacements().texts || !slices.Contains(
		[]string{
			substringMethod, trimStartMethod, trimEndMethod, indexOfMethod, lastIndexOfMethod,
			startsWithMethod, endsWithMethod, includesMethod, charAtMethod, atMethod,
		}, source.method,
	) {
		return nil
	}

	// A loop compares the texts themselves: a number for the length has a largest value, which
	// would hide that a text gets longer in every round.
	source.length = prover.knownLength(source.size.term)
	source.arguments = prover.whereCallRan(source.arguments)

	if prover.isRecursive() {
		source.size.term = prover.lengthOfText(
			source.size.term, nodeText(prover.file, source.callee.Expression()),
		)
		source.length = source.size.term
	}

	return source
}

// whereCallRan are the arguments of a call that ran: every text that one of them reads was there.
func (prover *prover) whereCallRan(arguments []value) []value {
	if len(prover.guarded) == settings.EmptyLength {
		return arguments
	}

	present := slices.Clone(arguments)

	for index := range present {
		if present[index].isScalar() {
			present[index].term = prover.whilePresent(present[index].term)
		}
	}

	return present
}

// listSource is partSourceOf for a method of a list.
func (prover *prover) listSource(source *partSource, receiver value) *partSource {
	list := source.callee.Expression()

	length, isKnown := prover.lengthOfList(list, receiver)
	if !isKnown || !slices.Contains(append(
		listsOfParts(), popMethod, shiftMethod, spliceMethod, indexOfMethod, atMethod,
	), source.method) ||
		// A list of which only the first length is known does not show how long it is after the call.
		source.changesList() && source.list == nil ||
		source.method == spliceMethod && len(source.arguments) > elementsBeforeInserted ||
		prover.analyzer.replacedOperationOf(list) != "" {
		return nil
	}

	source.size.term, source.length = length, length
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
	prover.noted.takenNames[symbol] = isAbsentWhen(absent)
}

// notePattern compares the list that a pattern takes apart with what the names of the
// pattern get: a name gets undefined behind the end of the list, and the names in front of
// a rest element take the first elements out of it. A name that is undefined does not show that the
// list has ended: an element can be undefined, and new Array(2) has none at its places
// (https://tc39.es/ecma262/#sec-runtime-semantics-iteratorbindinginitialization).
func (prover *prover) notePattern(pattern *shimast.Node, length smt.Term) {
	holdsNull := prover.analyzer.holdsNull(prover.analyzer.checker.GetTypeAtLocation(pattern))

	for position, element := range pattern.Elements() {
		symbol := prover.namedByPattern(element)
		if symbol != nil && element.AsBindingElement().DotDotDotToken != nil {
			prover.noteRest(symbol, length, position)
		} else if symbol != nil && !holdsNull {
			prover.noteTaken(symbol, element.Name(), smt.Or(
				smt.Not(smt.Compare(settings.GreaterThan, length, smt.Number(float64(position)))),
				prover.freshVariable(smt.Boolean),
			))
		}
	}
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
		prover.noted.takenNames[symbol] = isAbsentWhen(absent)
	}
}

// absenceOf says when a name is undefined whose value is not known, because it was taken out
// of a list that can have no element left.
func (prover *prover) absenceOf(node *shimast.Node) (smt.Term, bool) {
	if absent, isTaken := prover.noted.taken[skipOuter(node)]; isTaken {
		return absent(), true
	}

	symbol := prover.analyzer.variableOf(skipOuter(node))
	if symbol == nil {
		return smt.BooleanLiteral(false), false
	}

	absent, isTaken := prover.noted.takenNames[symbol]
	if !isTaken {
		return smt.BooleanLiteral(false), false
	}

	return absent(), true
}

// comparedWithUndefined evaluates the comparison with undefined of a known value, or of an
// expression of which only is known when it is undefined (absenceOf).
func (prover *prover) comparedWithUndefined(node *shimast.Node, left, right value) (smt.Term, bool) {
	expression := node.AsBinaryExpression()

	name := expression.Left
	if isUndefined(left) {
		name, left, right = expression.Right, right, left
	}

	if !isUndefined(right) || left.isKnown() && left.mayBeAbsent() {
		return undefinedComparison(expression.OperatorToken.Kind, left, right)
	}

	absent, isTaken := prover.absenceOf(name)
	if !isTaken {
		return undefinedComparison(expression.OperatorToken.Kind, left, right)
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
		prover.notePattern(variable.Name(), length)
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
	prover.notePattern(pattern, length)

	return length
}

// holdsNull reports whether an element of a list can be null, which it also can when its type
// does not say what it is, such as unknown and a type parameter.
func (analyzer *Analyzer) holdsNull(list *shimchecker.Type) bool {
	if list == nil || shimchecker.IsTupleType(list) {
		return true
	}

	elements := analyzer.typeArguments(list)

	return len(elements) != singleArgument ||
		slices.ContainsFunc(analyzer.unionParts(elements[settings.FirstElement]), func(part *shimchecker.Type) bool {
			return part.Flags()&shimchecker.TypeFlagsNull != noFlags ||
				part.Flags()&shimchecker.TypeFlagsObject == noFlags && !isPrimitiveType(part)
		})
}

// isListMadeHere reports whether a list is one that the language or the library has made in the
// program: its methods are those of the library.
func (analyzer *Analyzer) isListMadeHere(list *shimast.Node) bool {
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
		analyzer.isListMadeHere(skipOuter(list.Expression()).Expression())
}

// getsListMadeHere is isListMadeHere for the list that a variable has for ever.
func (analyzer *Analyzer) getsListMadeHere(symbol *shimast.Symbol) bool {
	declaration := symbol.ValueDeclaration()
	if declaration == nil || analyzer.structures.getsOtherValues(symbol) {
		return false
	}

	if declaration.Kind == shimast.KindBindingElement {
		return declaration.AsBindingElement().DotDotDotToken != nil &&
			declaration.Parent.Kind == shimast.KindArrayBindingPattern
	}

	return analyzer.holdsNewValue(symbol) && analyzer.isListMadeHere(declaration.Initializer())
}

// comparePart is the result of a method that gives a part, when it is known how long the part
// is, or how long the list is from which the method took an element.
func (prover *prover) comparePart(source *partSource, result value) value {
	if source == nil {
		return result
	}

	switch {
	case source.changesList():
		prover.compareTaken(source)
	case source.method == atMethod:
		prover.noteRead(source.callee.Parent, source.size)
	case source.method == indexOfMethod || source.method == lastIndexOfMethod:
		prover.noteFound(source, result)
	case source.asksForText():
		prover.noteText(source, result)
	case result.array != nil:
		length := prover.snapshotOf(result.array).length
		prover.noted.resultLengths[source.callee.Parent] = length
		prover.assumePart(source, length)
	case isPresentValue(&result, smt.String):
		prover.compareTextPart(source, result.term)
	default:
		// How long the result is, is not known.
	}

	return result
}

// compareTextPart says how long the part of a text is. A text that is asked for as itself is compared
// as one, too.
func (prover *prover) compareTextPart(source *partSource, part smt.Term) {
	label := nodeText(prover.file, source.callee)

	if source.size.term.Sort == smt.String {
		prover.assumeText(source.lengthOfPart(part, source.leavesOut()), label+partLengthLabel)
	} else {
		prover.assumePart(source, prover.lengthOfText(part, label+"(...)"))
	}
}

// isPresentValue reports whether a value is one of a sort that is never undefined.
func isPresentValue(current *value, sort smt.Sort) bool {
	return current.isScalar() && !current.mayBeAbsent() && current.term.Sort == sort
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

	facts := source.lengthOfPart(length, source.leavesOut())

	// Only an element that was there and was taken out is a value.
	if source.takesElement() && !source.holdsNull {
		absent := prover.freshVariable(smt.Boolean)
		prover.noted.taken[source.callee.Parent] = isAbsentWhen(absent)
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

// noteSlice is comparePart for a slice of a text. A loop knows more about one whose bounds are written.
func (prover *prover) noteSlice(call *textCallee, bounds []smt.Term, result value) {
	size, length := call.text, prover.knownLength(call.text)

	switch {
	case prover.isRecursive():
		size = prover.lengthOfText(call.text, nodeText(prover.file, call.node))
		length = size
	case !hasLoop(prover.scope):
		return
	default:
	}

	arguments := make([]value, settings.EmptyLength, len(bounds))
	for _, bound := range bounds {
		arguments = append(arguments, scalarValue(bound))
	}

	_ = prover.comparePart(&partSource{
		callee: call.node, list: nil, arguments: prover.whereCallRan(arguments), written: call.node.Arguments(),
		method:    sliceMethod,
		holdsNull: true, isList: false, size: partSize{term: size}, length: length,
	}, result)
}

// asksForText reports whether the method says that the text has another one.
func (source *partSource) asksForText() bool {
	return slices.Contains([]string{startsWithMethod, endsWithMethod, includesMethod}, source.method)
}

// noteText says that a text that has another one with a letter has a letter itself
// (https://tc39.es/ecma262/multipage/text-processing.html#sec-string.prototype.startswith).
func (prover *prover) noteText(source *partSource, result value) {
	if len(source.arguments) != singleArgument || !result.isScalar() || result.term.Sort != smt.Boolean ||
		!smt.IsFilledLiteral(source.arguments[settings.FirstArgument].term) {
		return
	}

	prover.assumeText(
		implies(result.term, source.size.isFilled()),
		nodeText(prover.file, source.callee)+"(...): a text that has another one is not empty",
	)
}

// assumeText assumes something about texts that no later round can change.
func (prover *prover) assumeText(fact smt.Term, label string) {
	first := len(prover.hypotheses)
	prover.assume([]smt.Term{fact}, label)

	for position := first; position < len(prover.hypotheses); position++ {
		prover.noted.aboutTexts[position] = true
	}
}

// noteFound says where a text or a list finds something: at a place in front of its end, and
// not in front of the place where the search starts. A list counts a start below zero from its end
// (https://tc39.es/ecma262/multipage/text-processing.html#sec-string.prototype.indexof,
// https://tc39.es/ecma262/multipage/indexed-collections.html#sec-array.prototype.indexof).
//
// In a loop only the ranges of the numbers get these facts: z3 does not decide the questions about
// them within minutes.
func (prover *prover) noteFound(source *partSource, result value) {
	if len(source.arguments) == settings.EmptyLength || !isPresentValue(&result, smt.Float) {
		return
	}

	size := source.size.term
	if size.Sort == smt.String {
		size = prover.lengthOfText(size, nodeText(prover.file, source.callee.Expression()))
	}

	// An empty text is also found behind the last letter, and there in front of a start that is
	// larger than the length.
	placed := append([]smt.Term{implies(
		smt.Compare(settings.GreaterOrEqual, result.term, smt.Number(settings.Zero)),
		smt.Compare(settings.LessThan, result.term, size),
	)}, source.foundBehindStart(result.term)...)

	facts := append([]smt.Term{
		smt.IsSafeInteger(result.term),
		smt.Compare(settings.GreaterOrEqual, result.term, smt.Number(notFound)),
	}, prover.placedFacts(source, placed)...)

	first := len(prover.hypotheses)
	prover.assume(facts, nodeText(prover.file, source.callee)+"(...): the place of a found text or element")

	for position := first; position < len(prover.hypotheses) && !prover.isRecursive(); position++ {
		prover.noted.places[position] = source.callee.Expression()
	}
}

// placedFacts are facts about the place of an element or of a text that is not empty, as far as the
// search is known to be one for it. A loop also learns them for a text that only a condition of the
// program knows not to be empty.
func (prover *prover) placedFacts(source *partSource, facts []smt.Term) []smt.Term {
	searched := source.arguments[settings.FirstArgument]

	switch {
	case source.isList, smt.IsFilledLiteral(searched.term):
		return facts
	case prover.isRecursive(), !isPresentValue(&searched, smt.String):
		return nil
	default:
		searchedSize := partSize{
			term: prover.lengthOfText(searched.term, nodeText(prover.file, source.written[settings.FirstArgument])),
		}

		return []smt.Term{implies(searchedSize.isFilled(), smt.And(facts...))}
	}
}

// foundBehindStart says that indexOf finds nothing in front of the place where it starts, when the
// call gives one.
func (source *partSource) foundBehindStart(place smt.Term) []smt.Term {
	if source.method != indexOfMethod || len(source.arguments) <= settings.SecondArgument {
		return nil
	}

	start := source.arguments[settings.SecondArgument]
	if !start.isScalar() || start.term.Sort != smt.Float {
		return nil
	}

	absent := smt.BooleanLiteral(false)
	if start.mayBeAbsent() {
		absent = *start.absent
	}

	return []smt.Term{smt.Or(
		absent,
		smt.Equal(place, smt.Number(notFound)), smt.Not(smt.IsInteger(start.term)),
		smt.Compare(settings.LessThan, start.term, smt.Number(settings.Zero)),
		smt.Compare(settings.GreaterOrEqual, place, start.term),
	)}
}

// changesList reports whether the method takes elements out of the list itself.
func (source *partSource) changesList() bool {
	return source.takesElement() || source.method == spliceMethod
}

// takesElement reports whether the method takes one element out of the list itself, and gives it.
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
		if len(source.arguments) <= settings.SecondArgument || isUndefined(source.arguments[settings.SecondArgument]) {
			return source.when(settings.FirstArgument, isBehindFirst)
		}

		// The smaller one of two bounds is the start, and the larger one the end.
		return smt.Or(source.whenBoth(source.isBehindFirstOrEnd), source.whenBoth(source.isInFrontOfEnd))
	case popMethod, shiftMethod:
		return smt.BooleanLiteral(true)
	case spliceMethod:
		return source.takesOut()
	default:
		return smt.BooleanLiteral(false)
	}
}

// takesOut says when splice takes an element out of a list that has one: it starts in the list, and
// it takes at least one element, or all that follow
// (https://tc39.es/ecma262/multipage/indexed-collections.html#sec-array.prototype.splice).
func (source *partSource) takesOut() smt.Term {
	inside := source.when(settings.FirstArgument, func(start smt.Term) smt.Term {
		return smt.Compare(settings.LessThan, start, source.size.term)
	})

	if len(source.arguments) <= settings.SecondArgument {
		return inside
	}

	return smt.And(inside, source.when(settings.SecondArgument, isBehindFirst))
}

// whenBoth is a condition about both bounds of a part.
func (source *partSource) whenBoth(holds func(argument smt.Term) smt.Term) smt.Term {
	return smt.And(source.when(settings.FirstArgument, holds), source.when(settings.SecondArgument, holds))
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

// isBehindFirstOrEnd is isBehindFirst for a source that has an element or a letter: then its length is
// at least one.
func (source *partSource) isBehindFirstOrEnd(position smt.Term) smt.Term {
	if source.length.Text != "" && position.Text == source.length.Text {
		return smt.BooleanLiteral(true)
	}

	return isBehindFirst(position)
}

func isBehindFirst(position smt.Term) smt.Term {
	return smt.Compare(settings.GreaterOrEqual, position, smt.Number(firstLength))
}

// startsBehindFirst says that slice begins behind the first element. A start below zero is
// counted from the end, and one that lies in front of the list is the start of the list.
func (source *partSource) startsBehindFirst(start smt.Term) smt.Term {
	return smt.Or(isBehindFirst(start), smt.And(
		smt.Compare(settings.LessOrEqual, start, smt.Number(-firstLength)),
		smt.Compare(settings.GreaterThan, start, smt.Negate(source.size.number())),
	))
}

// endsBeforeLast says that slice ends in front of the last element.
func (source *partSource) endsBeforeLast(end smt.Term) smt.Term {
	return smt.Or(
		smt.Compare(settings.LessOrEqual, end, smt.Number(-firstLength)), source.isInFrontOfEnd(end),
	)
}

// isInFrontOfEnd says that a position is below the length. The length without a written number of
// at least one always is, because every length is a safe integer: no limit of a length has to
// be known for that.
func (source *partSource) isInFrontOfEnd(position smt.Term) smt.Term {
	for _, argument := range source.written {
		if source.length.Text != "" && (partSize{term: source.length}).isLessened(position, skipOuter(argument)) {
			return smt.BooleanLiteral(true)
		}
	}

	if position.Text == smt.Number(settings.EmptyLength).Text {
		return smt.BooleanLiteral(true)
	}

	return smt.Compare(settings.LessThan, position, source.size.number())
}

// number is a size as a number.
func (size partSize) number() smt.Term {
	if size.term.Sort == smt.String {
		return smt.Length(size.term)
	}

	return size.term
}

// isLessened reports whether a number is a length without the number of at least one that an
// expression takes from it: length - 1, length -= 1 and length--.
func (size partSize) isLessened(number smt.Term, expression *shimast.Node) bool {
	taken := float64(firstLength)

	if expression.Kind == shimast.KindBinaryExpression {
		written, isWritten := literalNumber(expression.AsBinaryExpression().Right)
		if !isWritten {
			return false
		}

		taken = written
	}

	return taken >= firstLength &&
		number.Text == smt.Arithmetic(settings.Subtraction, size.term, smt.Number(taken)).Text
}

// noteRead says that a read of an element or a letter gives undefined when the list or the text is
// empty (https://tc39.es/ecma262/multipage/indexed-collections.html#sec-array.prototype.at).
func (prover *prover) noteRead(read *shimast.Node, size partSize) {
	absent := prover.freshVariable(smt.Boolean)
	prover.noted.taken[read] = isAbsentWhen(absent)
	prover.assume(
		[]smt.Term{smt.Or(absent, size.isFilled())}, nodeText(prover.file, read)+": nothing stands in an empty one",
	)
}

// noteLetter says when text[index] is undefined: a letter stands at every integer from 0 to in front
// of the length
// (https://tc39.es/ecma262/multipage/ordinary-and-exotic-objects-behaviours.html#sec-stringgetownproperty).
func (prover *prover) noteLetter(node *shimast.Node, text, index value) {
	if !isPresentValue(&text, smt.String) || !isPresentValue(&index, smt.Float) {
		return
	}

	prover.noted.taken[node] = func() smt.Term {
		length := prover.lengthOfText(text.term, nodeText(prover.file, node.Expression()))

		return smt.Not(smt.And(
			smt.IsInteger(index.term),
			smt.Compare(settings.GreaterOrEqual, index.term, smt.Number(shortestLength)),
			smt.Compare(settings.LessThan, index.term, length),
		))
	}
}

// writtenLength is a list whose length gets a value, with the length that it had.
type writtenLength struct {
	list   *arrayHandle
	before partSize
}

// writtenLengthOf is the list whose length an assignment writes in code that can run itself again,
// or nil.
func (prover *prover) writtenLengthOf(assigned *shimast.Node) *writtenLength {
	if !prover.isRecursive() || assigned.Kind != shimast.KindPropertyAccessExpression ||
		assigned.Name().Text() != lengthProperty {
		return nil
	}

	list := prover.value(assigned.Expression())
	if list.array == nil || list.mayBeAbsent() {
		return nil
	}

	return &writtenLength{list: list.array, before: partSize{term: prover.snapshotOf(list.array).length}}
}

// noteWrittenLength says that a list has the length that it got: every other value throws a
// RangeError
// (https://tc39.es/ecma262/multipage/ordinary-and-exotic-objects-behaviours.html#sec-arraysetlength).
func (prover *prover) noteWrittenLength(assigned *shimast.Node, written *writtenLength, stored value) {
	if written == nil || !isPresentValue(&stored, smt.Float) {
		return
	}

	length := prover.snapshotOf(written.list).length
	if length.Text == written.before.term.Text {
		return
	}

	facts := []smt.Term{
		smt.Compare(settings.GreaterOrEqual, length, stored.term),
		smt.Compare(settings.LessOrEqual, length, stored.term),
	}

	change := assigned.Parent
	if change.Kind == shimast.KindBinaryExpression &&
		change.AsBinaryExpression().OperatorToken.Kind == shimast.KindEqualsToken {
		change = skipOuter(change.AsBinaryExpression().Right)
	}

	if written.before.isLessened(stored.term, change) {
		facts = append(facts, partSize{term: length}.isShorterThan(written.before))
	}

	prover.assume(
		[]smt.Term{implies(smt.And(prover.path...), smt.And(facts...))},
		nodeText(prover.file, assigned)+": the length that the list got",
	)
}
