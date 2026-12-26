package analyze

import (
	"maps"
	"slices"
	"strconv"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// isSteadyRead reports whether a field or an element that a loop reads has the same
// value in every round, or is the length of a list or a text that gets no larger. The
// code of the program shows it. Where other code can run in the loop too, the emitted
// code checks it, or the value counts as one that changes.
func (found *growth) isSteadyRead(node *shimast.Node) bool {
	if node == nil || !isMemberRead(node) {
		return false
	}

	isLength := node.Kind == shimast.KindPropertyAccessExpression && node.Name().Text() == lengthProperty
	isSteady := isLength && found.keepsSize(node.Expression()) || !isLength && found.keepsPath(node)

	if !isSteady || !found.foreign || isLength && found.holdsLength(node.Expression()) {
		return isSteady
	}

	return found.checksLimit(node, isLength)
}

// holdsLength reports whether no code outside of the program can change the length of
// a value: a text that a variable holds, or a list that nothing else does.
func (found *growth) holdsLength(value *shimast.Node) bool {
	symbol := found.analyzer.variableOf(value)

	return symbol != nil && outerAssertion(value) == nil &&
		(found.analyzer.isPrimitive(value) || found.analyzer.isOnlyHolder(symbol, found.loop))
}

// checksLimit notes the check of a value that a loop reads, and reports whether there
// is one. A length may only fall where the condition of the loop compares it with a
// smaller value: the loop then ends earlier. Everywhere else it has to stay the same. A
// field is checked only as a limit in the condition of the loop, because a program can
// read one that another program changes on purpose.
func (found *growth) checksLimit(node *shimast.Node, isLength bool) bool {
	if !isInside(node, found.loop) || node.Flags&shimast.NodeFlagsOptionalChain != noFlags || isWriteTarget(node) {
		return false
	}

	direction, isLimit := found.limitOf(node, isLength)

	switch {
	case isLimit:
	case isLength && len(found.shortened) == settings.EmptyLength:
		direction = staysSame
	default:
		return false
	}

	found.limits[node] = direction

	return true
}

// limitOf is the side of a comparison in the condition of the loop on which a value
// stands. A length can be a part of the larger side, such as values.length - 1.
func (found *growth) limitOf(node *shimast.Node, isLength bool) (limitGuard, bool) {
	condition := goesOnWhile(found.loop)
	if condition == nil {
		return staysSame, false
	}

	file := sourceFileOf(node)
	text := nodeText(file, node)
	isRead := func(part *shimast.Node) bool { return isMemberRead(part) && nodeText(file, part) == text }

	for _, part := range conjunctsOf(condition) {
		smaller, larger, _ := lessThan(part)

		switch {
		case larger == nil:
		case isRead(larger) && (isLength || isNumberType(found.analyzer.checker.GetTypeAtLocation(node))):
			return neverRises, true
		case isLength && contains(larger, isRead) && !contains(smaller, isRead):
			return neverRises, true
		case isRead(smaller) && !isLength && isNumberType(found.analyzer.checker.GetTypeAtLocation(node)):
			return neverFalls, true
		default:
		}
	}

	return staysSame, false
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
		isSteady := found.isSteadyRead(read.node)

		if !isSteady && prover.analyzer.givesOwnValue(read.node) {
			continue
		}

		for _, constant := range read.constantsOf() {
			switch {
			case isSteady:
				steady[constant] = true
			case !read.index[constant]:
				open[constant] = true
			default:
			}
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
}

// isAbout reports whether a term rests on something that is doubted.
func (doubted *doubt) isAbout(current smt.Term) bool {
	return mentionsAny(current, doubted.constants) ||
		slices.ContainsFunc(doubted.bounds, func(bound string) bool { return strings.Contains(current.Text, bound) })
}

// addBound adds the term that says that an element is missing. One constant is no part
// of the text of another one, so it is compared by its name.
func (doubted *doubt) addBound(absent smt.Term) {
	bound := strings.TrimSuffix(strings.TrimPrefix(absent.Text, "(not "), settings.CloseParenthesis)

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
	doubted := &doubt{constants: map[string]bool{}, bounds: nil}
	if !found.foreign {
		return doubted
	}

	places := map[string]string{}

	for index := range prover.reads[current.reads.start:current.reads.end] {
		read := &prover.reads[current.reads.start+index]
		if read.node == nil || !isMemberRead(read.node) {
			continue
		}

		place := strconv.Itoa(read.node.End()) + read.node.Kind.String()
		if found.isSteadyRead(read.node) {
			place = nodeText(sourceFileOf(read.node), read.node)
		}

		if read.node.Kind == shimast.KindElementAccessExpression {
			doubted.addBound(prover.overState(absentTerm(read.read), current))
		}

		for _, constant := range read.valueConstants() {
			if known, isKnown := places[constant]; isKnown && known != place {
				doubted.constants[constant] = true
			}

			places[constant] = place
		}
	}

	return doubted
}

// valueConstants are the constants of a value without those of the bounds of an element.
func (current *readValue) valueConstants() []string {
	constants := current.constantsOf()
	if current.node.Kind != shimast.KindElementAccessExpression {
		return constants
	}

	own := map[string]bool{}
	addConstants(own, current.read.term)

	return slices.DeleteFunc(constants, func(constant string) bool { return !own[constant] || current.index[constant] })
}

// givesOwnValue reports whether an expression calls a function whose result depends on
// nothing but its arguments: one of an object of the library such as Math, or one of the
// project that reads no field, no element and no variable from outside of it.
func (analyzer *Analyzer) givesOwnValue(node *shimast.Node) bool {
	if node == nil || node.Kind != shimast.KindCallExpression {
		return false
	}

	callee := skipOuter(node.Expression())
	if accessedName(callee) != nil {
		object := skipOuter(callee.Expression())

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
		symbol := analyzer.checker.GetSymbolAtLocation(node)

		return symbol != nil && symbol.ValueDeclaration() != nil && isInside(symbol.ValueDeclaration(), function)
	case shimast.KindFunctionDeclaration, shimast.KindFunctionExpression, shimast.KindArrowFunction:
		if node != function {
			return false
		}
	case shimast.KindParameter, shimast.KindVariableDeclaration:
		if node.Name().Kind != shimast.KindIdentifier {
			return false
		}
	case shimast.KindBlock, shimast.KindExpressionStatement, shimast.KindIfStatement, shimast.KindReturnStatement,
		shimast.KindVariableStatement, shimast.KindVariableDeclarationList, shimast.KindConditionalExpression,
		shimast.KindParenthesizedExpression, shimast.KindBinaryExpression, shimast.KindPrefixUnaryExpression:
	default:
		return isPrimitiveLiteral(node) || node.Kind >= shimast.KindFirstToken && node.Kind <= shimast.KindLastToken
	}

	readsOnly := true

	node.ForEachChild(func(part *shimast.Node) bool {
		readsOnly = analyzer.readsOnlyArguments(part, function)

		return !readsOnly
	})

	return readsOnly
}

// holdsLoop reports whether a loop has another one in it.
func (analyzer *Analyzer) holdsLoop(loop *shimast.Node) bool {
	return holdsOutsideFunctions(loop, func(node *shimast.Node) bool {
		return node != loop && analyzer.loopKind(node) != ""
	})
}
