package analyze

import (
	"maps"
	"math"
	"slices"
	"strconv"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// nextElement is the step from an index to the length of a list that ends there.
const nextElement = 1

// isSteadyRead reports whether a field or an element that a loop reads has the same
// value in every round, or is the length of a list or a text that gets no larger. The
// code of the program shows it. Where other code can run in the loop too, the emitted
// code checks it, or the value counts as one that changes.
func (found *growth) isSteadyRead(node *shimast.Node) bool {
	switch {
	case node == nil || !isMemberRead(node):
		return false
	case node.Kind == shimast.KindPropertyAccessExpression && node.Name().Text() == lengthProperty:
		return found.isSteadyLength(node)
	default:
		return found.keepsPath(node) && (!found.foreign || found.checksNumber(node))
	}
}

// isSteadyLength is isSteadyRead for a length.
func (found *growth) isSteadyLength(node *shimast.Node) bool {
	if found.analyzer.isPageLength(node) {
		return found.analyzer.pageGrowthIn(found.loop, node.Expression()) == nil &&
			found.checks(node, found.sideInCondition(node, found.sideOfLength))
	}

	return found.keepsSize(node.Expression()) &&
		(!found.foreign || found.holdsLength(node.Expression()) || found.checksLength(node)) ||
		found.checksAdded(node)
}

// checksAdded is checksLength for a loop that calls functions which code outside of the program
// gives or that waits, and that makes the list longer in no other way. The emitted code lets the length
// rise by the elements that such a function, or other code during the wait, may add, so the limit of
// the loop stays below a number that no round moves. The length may decide only this limit: nothing
// else may read it.
func (found *growth) checksAdded(node *shimast.Node) bool {
	if !found.unknown || found.sideInCondition(node, found.sideOfLength) != neverRises ||
		found.readsOutsideCondition(node) {
		return false
	}

	others := found.analyzer.growthWithoutGiven(found.loop)

	return others.leavesOut() && !others.shortens() && others.numberedLength(node.Expression()) == settings.Zero &&
		others.keepsSize(node.Expression()) && found.checks(node, risesLittle)
}

// readsOutsideCondition reports whether a loop reads what a node reads at another place than its
// condition.
func (found *growth) readsOutsideCondition(node *shimast.Node) bool {
	condition, isRead := goesOnWhile(found.loop), readsText(node)

	return contains(found.loop, func(part *shimast.Node) bool {
		return isRead(part) && !isInside(part, condition)
	})
}

// holdsLength reports whether no code outside of the program can change the length of
// a value: a text that a variable holds, or a list that nothing else does.
func (found *growth) holdsLength(value *shimast.Node) bool {
	symbol := found.analyzer.variableOf(value)

	return symbol != nil && outerAssertion(value) == nil &&
		(found.analyzer.isPrimitive(value) || found.analyzer.isOnlyHolder(symbol, found.loop))
}

// checksLength notes the check of a length that a loop reads, and reports whether there is
// one. It may only fall where the condition of the loop compares it with a smaller value:
// the loop then ends earlier. Everywhere else it has to stay the same.
func (found *growth) checksLength(node *shimast.Node) bool {
	direction := found.sideInCondition(node, found.sideOfLength)

	if direction == staysSame && (found.shortens() || found.numberedLength(node.Expression()) != settings.Zero) {
		return false
	}

	return found.checks(node, direction)
}

// numberedLength is the largest length that the writes of the loop to elements at written
// numbers give a list, or zero without such a write. all[5] = 1 makes a list of one element
// six long, once, and no further round makes it longer.
func (found *growth) numberedLength(list *shimast.Node) float64 {
	longest := float64(settings.Zero)

	for _, target := range found.numbered {
		index, isNumber := literalNumber(target.AsElementAccessExpression().ArgumentExpression)
		if isNumber && found.analyzer.canMeet(target.Expression(), list) {
			longest = math.Max(longest, index+nextElement)
		}
	}

	return longest
}

// shortens reports whether a list can lose an element in the loop.
func (found *growth) shortens() bool {
	return found.isShorteningPath || len(found.placeText) > settings.EmptyLength
}

// checksNumber notes the check of a field that a loop reads, and reports whether there is
// one. A field is checked only as a limit in the condition of the loop, because a program
// can read one that another program changes on purpose.
func (found *growth) checksNumber(node *shimast.Node) bool {
	direction := found.sideInCondition(node, found.sideOfNumber)

	return direction != staysSame && found.checks(node, direction)
}

// checks notes the check of a value, and reports whether it has a place.
func (found *growth) checks(node *shimast.Node, direction limitGuard) bool {
	if !isInside(node, found.loop) || node.Flags&shimast.NodeFlagsOptionalChain != noFlags || isWriteTarget(node) {
		return false
	}

	found.limits[node] = direction

	return true
}

// sideInCondition is how a value may move by the first comparison in the condition of the
// loop that decides it, or staysSame. A length can be a part of the larger side, such as
// values.length - 1.
func (found *growth) sideInCondition(
	node *shimast.Node, sideOf func(node, smaller, larger *shimast.Node) limitGuard,
) limitGuard {
	condition := goesOnWhile(found.loop)
	if condition == nil {
		return staysSame
	}

	for _, part := range conjunctsOf(condition) {
		sides := lessThan(part)
		if sides.larger == nil {
			continue
		}

		if direction := sideOf(node, sides.smaller, sides.larger); direction != staysSame {
			return direction
		}
	}

	return staysSame
}

// readsText is a condition for a part of an expression: it reads what a node reads.
func readsText(node *shimast.Node) func(part *shimast.Node) bool {
	file := sourceFileOf(node)
	text := nodeText(file, node)

	return func(part *shimast.Node) bool { return isMemberRead(part) && nodeText(file, part) == text }
}

// sideOfLength is how a length may move that a comparison reads, or staysSame. When the length
// falls, the larger side may not rise: 100 / list.length does.
func (found *growth) sideOfLength(node, smaller, larger *shimast.Node) limitGuard {
	isRead := readsText(node)
	if reads(larger, isRead) && !reads(smaller, isRead) && found.fallsWith(larger, isRead) {
		return neverRises
	}

	return staysSame
}

// reads reports whether an expression is a part that is asked for, or has one.
func reads(expression *shimast.Node, isRead func(part *shimast.Node) bool) bool {
	return isRead(skipOuter(expression)) || contains(expression, isRead)
}

// fallsWith reports whether the number of an expression never rises while a value in it falls:
// the value itself, a sum, a difference that takes away something else, or a multiple with a
// number above zero. Rounding keeps this order
// (https://tc39.es/ecma262/multipage/ecmascript-data-types-and-values.html#sec-ecmascript-language-types-number-type).
func (found *growth) fallsWith(expression *shimast.Node, isRead func(part *shimast.Node) bool) bool {
	expression = skipOuter(expression)

	switch {
	case isRead(expression) || !reads(expression, isRead):
		return true
	case expression.Kind != shimast.KindBinaryExpression ||
		!isNumberType(found.analyzer.checker.GetTypeAtLocation(expression)):
		return false
	}

	return found.operationFallsWith(expression.AsBinaryExpression(), isRead)
}

// operationFallsWith is fallsWith for a sum, a difference or a multiple.
func (found *growth) operationFallsWith(
	operation *shimast.BinaryExpression,
	isRead func(part *shimast.Node) bool,
) bool {
	switch operation.OperatorToken.Kind {
	case shimast.KindPlusToken:
		return found.fallsWith(operation.Left, isRead) && found.fallsWith(operation.Right, isRead)
	case shimast.KindMinusToken:
		return found.fallsWith(operation.Left, isRead) && !reads(operation.Right, isRead)
	case shimast.KindAsteriskToken:
		return found.isMultiple(operation.Left, operation.Right, isRead) ||
			found.isMultiple(operation.Right, operation.Left, isRead)
	case shimast.KindSlashToken:
		return found.isMultiple(operation.Right, operation.Left, isRead)
	default:
		return false
	}
}

// isMultiple reports whether one side is a known number above zero, and the other one falls.
func (found *growth) isMultiple(factor, other *shimast.Node, isRead func(part *shimast.Node) bool) bool {
	return found.isFactor(factor) && found.fallsWith(other, isRead)
}

// isFactor reports whether an expression is a known number above zero.
func (found *growth) isFactor(expression *shimast.Node) bool {
	number, isKnown := found.analyzer.finiteNumber(expression)

	return isKnown && number > settings.Zero
}

// sideOfNumber is how a number may move that is one side of a comparison, or staysSame.
func (found *growth) sideOfNumber(node, smaller, larger *shimast.Node) limitGuard {
	isRead := readsText(node)

	switch {
	case !isNumberType(found.analyzer.checker.GetTypeAtLocation(node)):
		return staysSame
	case isRead(larger) && !reads(smaller, isRead):
		return neverRises
	case isRead(smaller) && !reads(larger, isRead):
		return neverFalls
	default:
		return staysSame
	}
}

func isNumberType(current *shimchecker.Type) bool {
	return current != nil && current.Flags()&shimchecker.TypeFlagsNumberLike != noFlags
}

// noteLimits makes the emitted code check the values that the proof of a loop takes for
// steady.
func (analyzer *Analyzer) noteLimits(loop *shimast.Node) {
	limits := analyzer.growthIn(loop).limits
	if len(limits) == settings.EmptyLength {
		return
	}

	if analyzer.guards.reads[loop] == nil {
		analyzer.guards.reads[loop] = map[*shimast.Node]limitGuard{}
	}

	maps.Copy(analyzer.guards.reads[loop], limits)
}

// checkedKnowledge is what may be assumed about a round of a loop that makes nothing
// larger while code can run that the program does not show. Such code can move a value
// that the round reads and that no check holds, and the largest value there is would
// hide that the limit of the loop moves away. So the hypotheses about such a value
// count for nothing, and the invariants, which can follow from them, are proven again.
func (prover *prover) checkedKnowledge(current *loop, found *growth, path []smt.Term) roundKnowledge {
	open := prover.movableConstants(current, found)
	if len(open) == settings.EmptyLength {
		return roundKnowledge{known: prover.allPositions(), path: path}
	}

	if prover.analyzer.holdsLoop(found.loop) {
		return prover.steadyKnowledge(current, found, path)
	}

	known := slices.DeleteFunc(positionsBefore(current.bodyHypotheses), func(position int) bool {
		mentioned := map[string]bool{}
		addConstants(mentioned, prover.hypotheses[position])

		for constant := range mentioned {
			if open[constant] {
				return true
			}
		}

		return false
	})

	return prover.withKept(current, roundKnowledge{known: known, path: path})
}

// movableConstants are the constants of the values that a round reads and that code
// from outside of the program can change without a check that notices it.
func (prover *prover) movableConstants(current *loop, found *growth) map[string]bool {
	open, steady := map[string]bool{}, map[string]bool{}

	for index := range prover.reads[current.reads.start:current.reads.end] {
		read := &prover.reads[current.reads.start+index]

		switch {
		case found.isSteadyRead(read.node):
			addAll(steady, read.constantsOf())
		case !prover.analyzer.givesOwnValue(read.node):
			isIndex := func(constant string) bool { return read.index[constant] }
			addAll(open, slices.DeleteFunc(read.movableOf(), isIndex))
		default:
		}
	}

	maps.DeleteFunc(open, func(constant string, _ bool) bool { return steady[constant] })

	return open
}

// doubt is what the proof of the end of a loop may not use in a condition.
type doubt struct {
	// constants are the values that a round reads at more than one place.
	constants map[string]bool
	// bounds are the terms that say that an element exists.
	bounds []string
	once   []readOnce
}

// decided is a term in which a condition of its own says whether an element is missing that the round
// reads once: whatever the read gives, every use of it gets the same answer.
func (doubted *doubt) decided(current smt.Term) smt.Term {
	for _, read := range doubted.once {
		if smt.HasPart(current, []string{read.bound.Text}) {
			current = smt.Replace(current, read.bound, read.answer)
		}
	}

	return current
}

// readOnce is an element that a round reads once.
type readOnce struct {
	// bound says that the index is in the bounds of the list, and answer is any condition.
	bound, answer smt.Term
}

// addOnce adds the elements that a round of a loop reads at one place, and there once. No condition
// of the program has the form of these bounds, so each of them in a term comes from the read.
func (prover *prover) addOnce(current *loop, doubted *doubt, overRound func(term smt.Term) smt.Term) {
	places := map[string]int{}
	reads := prover.reads[current.reads.start:current.reads.end]
	bounds := make([]smt.Term, len(reads))

	for index := range reads {
		bounds[index] = smt.Affirmed(overRound(absentTerm(reads[index].read)))
		places[bounds[index].Text]++
	}

	for index := range reads {
		bound := bounds[index]
		if places[bound.Text] == singleMember && slices.Contains(doubted.bounds, bound.Text) &&
			smt.JoinsAtLeast(bound, boundsOfIndex) && prover.readsElementOnce(current, reads[index].node) {
			doubted.once = append(doubted.once, readOnce{bound: bound, answer: prover.freshVariable(smt.Boolean)})
		}
	}
}

// readsElementOnce reports whether a node reads an element once in each round of a loop.
func (prover *prover) readsElementOnce(current *loop, node *shimast.Node) bool {
	return node != nil && node.Kind == shimast.KindElementAccessExpression &&
		prover.analyzer.loopAround(node) == current.node && enclosingFunction(node) == enclosingFunction(current.node)
}

// boundsOfIndex is the number of conditions that say together that an index is in the bounds of a
// list: it is there, it is an integer, it is not negative, and it is below the length.
const boundsOfIndex = 4

// isAbout reports whether a term rests on something that is doubted.
func (doubted *doubt) isAbout(current smt.Term) bool {
	return mentionsAny(current, doubted.constants) || smt.HasPart(current, doubted.bounds)
}

// addBound adds the term that says that an element is missing. One constant is no part
// of the text of another one, so it is compared by its name.
func (doubted *doubt) addBound(absent smt.Term) {
	bound := smt.Affirmed(absent).Text

	switch {
	case bound == settings.TrueText || bound == settings.FalseText:
	case slices.Contains(smt.Symbols(absent), bound):
		doubted.constants[bound] = true
	default:
		doubted.bounds = append(doubted.bounds, bound)
	}
}

// doubtOf is what a round reads in a way that the proof takes for one value while code
// can run that the program does not show. An accessor or a Proxy of another program can
// answer two reads in two ways: 3 in the condition of the loop and 0 behind it. Reads
// with the same text whose value the emitted code checks share one check, and count as
// one place. That an element exists does not follow from its index and the length
// either: other code can take the element away and leave the length as it is.
func (prover *prover) doubtOf(current *loop, found *growth) *doubt {
	doubted := &doubt{constants: map[string]bool{}, bounds: nil, once: nil}
	if !found.foreign {
		return doubted
	}

	places := map[string]string{}
	overRound := prover.overRound(current)

	for index := range prover.reads[current.reads.start:current.reads.end] {
		read := &prover.reads[current.reads.start+index]
		if read.node == nil || !isMemberRead(read.node) {
			continue
		}

		if read.node.Kind == shimast.KindElementAccessExpression {
			doubted.addBound(overRound(absentTerm(read.read)))
		}

		doubted.addPlace(places, read.valueConstants(), found.placeOf(read.node))
	}

	prover.guardTexts(current, found, doubted)
	prover.addOnce(current, doubted, overRound)

	return doubted
}

// placeOfTexts is the one place of all reads of the length of a text.
const placeOfTexts = "text"

// readsLengthOfText reports whether an expression is the length of a variable whose type is a text.
// No code can change the length of a text
// (https://tc39.es/ecma262/multipage/ecmascript-data-types-and-values.html#sec-ecmascript-language-types-string-type).
func (analyzer *Analyzer) readsLengthOfText(node *shimast.Node) bool {
	return node.Kind == shimast.KindPropertyAccessExpression && node.Name().Text() == lengthProperty &&
		analyzer.variableOf(node.Expression()) != nil &&
		hasTextType(analyzer.checker.GetTypeAtLocation(node.Expression()))
}

// guardTexts makes the emitted code check that a value whose length a round reads at several places
// is a text: an object of another program behind this type can give a length of its own to each read.
// A steady one is known to be a text, or checked already.
func (prover *prover) guardTexts(current *loop, found *growth, doubted *doubt) {
	for constant, expressions := range prover.textsOfLengths(current) {
		if !doubted.constants[constant] && len(expressions) > singleMember {
			prover.analyzer.guardTypes(slices.DeleteFunc(expressions, func(expression *shimast.Node) bool {
				return found.isSteadyRead(withOuter(expression).Parent)
			}), isText)
		}
	}
}

// textsOfLengths are the texts whose lengths a round reads, by the constants of these lengths.
func (prover *prover) textsOfLengths(current *loop) map[string][]*shimast.Node {
	texts := map[string][]*shimast.Node{}

	for index := range prover.reads[current.reads.start:current.reads.end] {
		read := &prover.reads[current.reads.start+index]
		if read.node == nil || !prover.analyzer.readsLengthOfText(read.node) {
			continue
		}

		for _, constant := range read.valueConstants() {
			texts[constant] = append(texts[constant], read.node.Expression())
		}
	}

	return texts
}

// placeOf is the place of a read: reads that share one check are at one place.
func (found *growth) placeOf(node *shimast.Node) string {
	if found.analyzer.readsLengthOfText(node) {
		return placeOfTexts
	}

	if found.isSteadyRead(node) {
		return nodeText(sourceFileOf(node), node)
	}

	return strconv.Itoa(node.End()) + node.Kind.String()
}

// addPlace doubts the constants that were read at another place before.
func (doubted *doubt) addPlace(places map[string]string, constants []string, place string) {
	for _, constant := range constants {
		if known, isKnown := places[constant]; isKnown && known != place {
			doubted.constants[constant] = true
		}

		places[constant] = place
	}
}

// movableOf are the constants of a value that code from outside can change. The bounds of an
// element are none of them: no condition that rests on such bounds counts (doubtOf), so
// for (let index = 0; index < size; index += 1) { use(items[index]); } keeps what is known
// about a size that was read in front of the loop.
func (current *readValue) movableOf() []string {
	if current.node != nil && current.namesElement() {
		return current.valueConstants()
	}

	return current.constantsOf()
}

// namesElement reports whether the value is that of an element, or the length of an element: both
// rest on the bounds of the element.
func (current *readValue) namesElement() bool {
	return current.node.Kind == shimast.KindElementAccessExpression || current.missing != nil
}

// valueConstants are the constants of a value without those of the bounds of an element.
func (current *readValue) valueConstants() []string {
	constants := current.constantsOf()
	if !current.namesElement() {
		return constants
	}

	term := current.read.term
	if current.missing != nil {
		term = smt.Replace(term, *current.missing, smt.BooleanLiteral(false))
	}

	own := map[string]bool{}
	addConstants(own, term)

	return slices.DeleteFunc(constants, func(constant string) bool { return !own[constant] || current.index[constant] })
}

// givesOwnValue reports whether an expression calls a function whose result depends on
// nothing but its arguments: one of an object of the library such as Math, a method of a text,
// which nothing can change, or one of the project that reads no field, no element and no variable from outside of it.
func (analyzer *Analyzer) givesOwnValue(node *shimast.Node) bool {
	if node == nil || node.Kind != shimast.KindCallExpression {
		return false
	}

	callee := skipOuter(node.Expression())
	if accessedName(callee) != nil {
		object := skipOuter(callee.Expression())
		if analyzer.callsTextMethod(node, callee) {
			return true
		}

		return object.Kind == shimast.KindIdentifier && analyzer.isGlobalLibrary(object)
	}

	function := analyzer.calledFunction(node, callee)

	return function != nil && !makesGenerator(function) && analyzer.readsOnlyArguments(function, function)
}

// readsOnlyArguments reports whether the code of a function has only names that it
// declares, numbers, texts and operators. Every other kind of syntax counts as one that
// reads something else.
func (analyzer *Analyzer) readsOnlyArguments(node, function *shimast.Node) bool {
	if isTypeNode(node) {
		return true
	}

	switch node.Kind {
	case shimast.KindIdentifier:
		return analyzer.isDeclaredIn(node, function)
	case shimast.KindFunctionDeclaration, shimast.KindFunctionExpression, shimast.KindArrowFunction:
		return node == function && analyzer.partsReadOnlyArguments(node, function)
	case shimast.KindParameter, shimast.KindVariableDeclaration:
		return node.Name().Kind == shimast.KindIdentifier && analyzer.partsReadOnlyArguments(node, function)
	case shimast.KindBlock, shimast.KindExpressionStatement, shimast.KindIfStatement, shimast.KindReturnStatement,
		shimast.KindVariableStatement, shimast.KindVariableDeclarationList, shimast.KindConditionalExpression,
		shimast.KindParenthesizedExpression, shimast.KindBinaryExpression, shimast.KindPrefixUnaryExpression:
		return analyzer.partsReadOnlyArguments(node, function)
	default:
		return isWrittenToken(node)
	}
}

// partsReadOnlyArguments is readsOnlyArguments for every part of a node.
func (analyzer *Analyzer) partsReadOnlyArguments(node, function *shimast.Node) bool {
	readsOnly := true

	node.ForEachChild(func(part *shimast.Node) bool {
		readsOnly = analyzer.readsOnlyArguments(part, function)

		return !readsOnly
	})

	return readsOnly
}

// isDeclaredIn reports whether a name is that of a variable that a function declares.
func (analyzer *Analyzer) isDeclaredIn(name, function *shimast.Node) bool {
	symbol := analyzer.checker.GetSymbolAtLocation(name)

	return symbol != nil && symbol.ValueDeclaration() != nil && isInside(symbol.ValueDeclaration(), function)
}

// isWrittenToken reports whether a node is a written value, an operator or a keyword.
func isWrittenToken(node *shimast.Node) bool {
	return isPrimitiveLiteral(node) || node.Kind >= shimast.KindFirstToken && node.Kind <= shimast.KindLastToken
}

// holdsLoop reports whether a loop has another one in it.
func (analyzer *Analyzer) holdsLoop(loop *shimast.Node) bool {
	return holdsOutsideFunctions(loop, func(node *shimast.Node) bool {
		return node != loop && analyzer.loopKind(node) != ""
	})
}
