package analyze

import (
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// textCallee is a call of a method of String.prototype on a known text.
type textCallee struct {
	node *shimast.Node
	// absent is the condition under which the text is undefined, and the call
	// throws.
	absent    smt.Term
	text      smt.Term
	arguments []value
}

// textMethods evaluates the methods of a text the prover models. Each one gets
// arguments that are numbers, texts or a regular expression.
func (prover *prover) textMethods() map[string]func(call *textCallee) value {
	return map[string]func(call *textCallee) value{
		"padStart":   prover.padStart,
		searchMethod: prover.search,
		sliceMethod:  prover.slice,
		splitMethod:  prover.split,
		"trim":       prover.trim,
	}
}

// textCall evaluates a call of a method of a text. The methods change nothing
// and run no code of the program: an argument is a number, a text or a regular
// expression literal.
func (prover *prover) textCall(node, callee *shimast.Node, receiver value) (value, bool) {
	if !receiver.isScalar() || receiver.term.Sort != smt.String {
		return unknownValue(), false
	}

	model, found := prover.textMethod(callee)
	if !found || !prover.analyzer.arePlainArguments(node.Arguments()) {
		return unknownValue(), false
	}

	arguments := prover.plainArguments(node.Arguments())

	call := &textCallee{node: node, absent: absentText(callee, receiver), text: receiver.term, arguments: arguments}

	result := model(call)
	if result.isScalar() {
		result = scalarValue(prover.whenPresent(node, call.absent, result.term))
	}

	return result, true
}

// absentText is the condition under which the text of a method that runs is undefined. Behind ?.
// the method runs only for a text that is there, and chain adds the other case to the result.
func absentText(callee *shimast.Node, receiver value) smt.Term {
	if isChainStart(callee) {
		return smt.BooleanLiteral(false)
	}

	return absentTerm(receiver)
}

// textMethod is the model of the method of a text that a callee names.
func (prover *prover) textMethod(callee *shimast.Node) (func(call *textCallee) value, bool) {
	name := accessedName(callee)
	if name == nil {
		return nil, false
	}

	model, found := prover.textMethods()[name.Text()]

	return model, found && prover.analyzer.isGlobalLibrary(name)
}

// accessedName is the name in object.name and in object["name"], or nil for any
// other node.
func accessedName(access *shimast.Node) *shimast.Node {
	switch access.Kind {
	case shimast.KindPropertyAccessExpression:
		return access.AsPropertyAccessExpression().Name()
	case shimast.KindElementAccessExpression:
		name := skipOuter(access.AsElementAccessExpression().ArgumentExpression)
		if name.Kind == shimast.KindStringLiteral || name.Kind == shimast.KindNoSubstitutionTemplateLiteral {
			return name
		}
	default:
	}

	return nil
}

// plainArguments evaluates the arguments of a method of a text. Every method
// takes undefined for an argument that is left out, so the last ones that are
// undefined are left out here.
func (prover *prover) plainArguments(nodes []*shimast.Node) []value {
	arguments := make([]value, settings.EmptyLength, len(nodes))
	for _, argument := range nodes {
		arguments = append(arguments, prover.plainArgument(argument))
	}

	for len(arguments) > settings.EmptyLength && isUndefined(arguments[len(arguments)-singleArgument]) {
		arguments = arguments[:len(arguments)-singleArgument]
	}

	return arguments
}

// guardedValue is what whenPresent gave, and what it is for a text that is
// present.
type guardedValue struct {
	term    smt.Term
	present smt.Term
}

// whenPresent is what a call or a property of a text gives when the text is
// present, and a value the prover does not analyse otherwise, because JavaScript
// throws. A counterexample with a text that is
// present is real.
func (prover *prover) whenPresent(node *shimast.Node, absent, result smt.Term) smt.Term {
	if absent.Text == settings.FalseText || prover.excludes(absent) {
		return result
	}

	label := nodeText(prover.file, node) + " (read from a value that can be undefined)"
	otherwise := prover.opaqueValue(result.Sort, label).term
	present := smt.Not(absent)
	prover.opaque[len(prover.opaque)-singleArgument].witness = &present
	guarded := smt.IfThenElse(absent, otherwise, result)
	prover.guarded = append(prover.guarded, guardedValue{term: guarded, present: result})

	return guarded
}

// whilePresent is a term with every text in it present.
func (prover *prover) whilePresent(current smt.Term) smt.Term {
	for _, guarded := range prover.guarded {
		current = smt.Replace(current, guarded.term, guarded.present)
	}

	return current
}

// excludes reports whether a condition of the path is that another one is
// false.
func (prover *prover) excludes(condition smt.Term) bool {
	negated := smt.Not(condition)

	return slices.ContainsFunc(prover.path, func(known smt.Term) bool { return known.Text == negated.Text })
}

// callsTextMethod reports whether a call runs a method of a text or a number of
// the standard library that changes no object. A function put in the place of the
// method can change one, and so can the conversion of a value to a text or a
// number, also of one whose type an assertion gives, and a callback.
func (analyzer *Analyzer) callsTextMethod(node, callee *shimast.Node) bool {
	if !isMemberAccess(callee) || !analyzer.callsStandardLibrary(node) ||
		!analyzer.arePlainArguments(node.Arguments()) {
		return false
	}

	name, known := analyzer.accessedName(callee)
	if !known || !analyzer.isOfText(callee) {
		return false
	}

	return analyzer.isUndisturbed(callee, name, node.Arguments()) && !analyzer.conversionRuns(callee.Expression()) &&
		!analyzer.expressionRuns(callee, name, node.Arguments()) &&
		all(node.Arguments(), func(argument *shimast.Node) bool {
			return analyzer.regularExpression(argument) != nil || !analyzer.conversionRuns(argument)
		})
}

// isUndisturbed reports whether no function that the program put in the place of a function of the
// library can change an object there, and no argument hides one.
func (analyzer *Analyzer) isUndisturbed(callee *shimast.Node, name string, arguments []*shimast.Node) bool {
	disturbed := analyzer.disturbedByMethod(callee, name)

	return disturbed.changesNothing() && !slices.ContainsFunc(arguments, analyzer.canHideObject)
}

// isOfText reports whether a member is one of a text or a number.
func (analyzer *Analyzer) isOfText(callee *shimast.Node) bool {
	_, isScalar := analyzer.sortOfType(callee.Expression())

	return isScalar
}

// expressionRuns reports whether a method of a text can run a function of the project
// that changes something where it reaches a regular expression: exec, the flags and
// the symbols. The method asks a text for its symbol too, and match makes a regular
// expression from a text (ECMAScript, RegExpExec, GetMethod).
func (analyzer *Analyzer) expressionRuns(callee *shimast.Node, name string, arguments []*shimast.Node) bool {
	return analyzer.isOfText(callee) && slices.Contains(patternMethods(), name) &&
		analyzer.libraryRuns(slices.Concat([]*shimast.Node{callee.Expression()}, arguments), matchMember, speciesMember)
}

// patternMethods are the methods of a text that take a regular expression.
func patternMethods() []string {
	return []string{matchMethod, matchAllMethod, replaceMethod, replaceAllMethod, searchMethod, splitMethod}
}

// callsPlainReader reports whether a call runs a global function or a function of a global object of
// the standard library that only reads its arguments, such as Number(text) or JSON.parse(text), and
// no argument is an object. A function put in its place can change an object, and so can a callback
// and the conversion of an object that an assertion hides.
func (analyzer *Analyzer) callsPlainReader(node, callee *shimast.Node) bool {
	callee = skipOuter(callee)

	if node.Kind != shimast.KindCallExpression || !analyzer.callsStandardLibrary(node) ||
		!analyzer.namesGlobalFunction(callee) || slices.ContainsFunc(node.Arguments(), isSpread) ||
		!analyzer.arePrimitive(node.Arguments()) {
		return false
	}

	function := standardFunctionOf(analyzer.checker.GetResolvedSignature(node).Declaration())
	if !isReading(function) || resumesCode(function) || iterates(node, function) {
		return false
	}

	name := callee
	if isMemberAccess(callee) {
		name = memberNameOf(callee)
	}

	return analyzer.isUndisturbed(callee, name.Text(), node.Arguments())
}

// namesGlobalFunction reports whether a callee is a global function of the library, or a function of
// one of its global objects.
func (analyzer *Analyzer) namesGlobalFunction(callee *shimast.Node) bool {
	return (callee.Kind == shimast.KindIdentifier || analyzer.isNamespace(callee)) && analyzer.namesLibrary(callee)
}

// canHideObject reports whether an object of the program can stand behind the type of a number or a
// text, as in { toString } as unknown as string: its conversion runs code. Where the search does not
// know the values, a declared type answers, because it is checked while the program runs.
func (analyzer *Analyzer) canHideObject(expression *shimast.Node) bool {
	if analyzer.regularExpression(expression) != nil {
		return false
	}

	flow := analyzer.givenFlow()
	cell := flow.of(skipOuter(expression))
	flow.spread()

	isChecked := flow.isChecked(expression)
	if flow.isLost() || cell == nil {
		return !isChecked
	}

	return slices.ContainsFunc(cell.inOrder, func(held *entity) bool {
		switch held.kind {
		case functionEntity, classEntity:
			return true
		case objectEntity:
			// The list that split makes stands for its elements too.
			return !isChecked || held.node == nil || held.node.Kind != shimast.KindCallExpression
		default:
			return false
		}
	})
}

// arePlainArguments reports whether every argument is a number, a text,
// undefined or a regular expression literal, whose conversion runs no code of
// the program.
func (analyzer *Analyzer) arePlainArguments(arguments []*shimast.Node) bool {
	return !slices.ContainsFunc(arguments, func(argument *shimast.Node) bool {
		return argument.Kind == shimast.KindSpreadElement || !analyzer.isPlainArgument(argument)
	})
}

func (analyzer *Analyzer) isPlainArgument(argument *shimast.Node) bool {
	if analyzer.regularExpression(argument) != nil ||
		analyzer.checker.GetTypeAtLocation(argument).Flags()&shimchecker.TypeFlagsUndefined != noFlags {
		return true
	}

	sort, found := analyzer.sortOfType(argument)

	return found && sort != smt.Boolean
}

// plainArgument evaluates an argument; a regular expression has no value.
func (prover *prover) plainArgument(argument *shimast.Node) value {
	if prover.analyzer.regularExpression(argument) != nil {
		return unknownValue()
	}

	return prover.value(argument)
}

// regularExpression is the regular expression literal an expression is, in place
// or as the initial value of a constant that nothing changes, or nil. Any other
// value of the type RegExp can be an object with methods of its own.
func (analyzer *Analyzer) regularExpression(node *shimast.Node) *shimast.Node {
	object := analyzer.builtInObject(node)
	if object.Kind != shimast.KindRegularExpressionLiteral {
		return nil
	}

	return object
}

// argument is the argument at a position, or false without one that is a known
// value of the sort.
func (call *textCallee) argument(position int, sort smt.Sort) (smt.Term, bool) {
	var none smt.Term

	if position >= len(call.arguments) {
		return none, false
	}

	current := call.arguments[position]
	if !current.isScalar() || current.mayBeAbsent() || current.term.Sort != sort {
		return none, false
	}

	return current.term, true
}

// literal is the number at a position when it is known.
func (call *textCallee) literal(position int) (float64, bool) {
	number, found := call.argument(position, smt.Float)
	if !found {
		return settings.NoNumber, false
	}

	return number.NumberLiteral()
}

// slice is text.slice(start, end).
func (prover *prover) slice(call *textCallee) value {
	start, startKnown := float64(settings.Zero), true
	if len(call.arguments) > settings.FirstArgument {
		start, startKnown = call.literal(settings.FirstArgument)
	}

	var end *float64

	endKnown := true

	if len(call.arguments) > settings.SecondArgument {
		var bound float64

		bound, endKnown = call.literal(settings.SecondArgument)
		end = &bound
	}

	if startKnown && endKnown {
		result := scalarValue(smt.Slice(prover.named(call.text), start, end))
		if bounds, known := call.bounds(); known && prover.isRecursive() {
			prover.noteSlice(call, bounds, result)
		}

		return result
	}

	return prover.sliceBetween(call)
}

// sliceBetween is text.slice(start, end) for bounds that are no literals: a part
// of the text whose length follows from the bounds. The empty part and the whole
// text are known; a counterexample with another part is not real.
func (prover *prover) sliceBetween(call *textCallee) value {
	label := nodeText(prover.file, call.node)
	result := prover.opaqueValue(smt.String, label+" (a part of a text)")
	part := &prover.opaque[len(prover.opaque)-singleArgument]
	facts := []smt.Term{smt.NotShorter(call.text, result.term)}

	if bounds, known := call.bounds(); known {
		whole := prover.lengthOfText(call.text, label)
		length := prover.lengthOfText(result.term, label)
		isWhole := smt.Equal(length, whole)
		witness := smt.Or(isWhole, smt.Equal(length, smt.Number(settings.EmptyLength)))
		part.witness = &witness

		from, until := smt.Number(settings.Zero), whole
		if len(bounds) > settings.FirstArgument {
			from = prover.position(whole, bounds[settings.FirstArgument], label)
		}

		if len(bounds) > settings.SecondArgument {
			until = prover.position(whole, bounds[settings.SecondArgument], label)
		}

		facts = append(facts, implies(isWhole, smt.Equal(result.term, call.text)))
		facts = append(facts, smt.SliceFacts(from, until, length)...)

		prover.define(smt.Equal(length, smt.SliceLength(from, until)))
	}

	prover.assume(facts, label+": a part of a text")

	if bounds, known := call.bounds(); known {
		prover.noteSlice(call, bounds, result)
	}

	return result
}

// named is a text under a name of its own when it is the result of an operation.
// An operation writes its text several times into its result, so a chain of them
// would make a term that doubles with each one.
func (prover *prover) named(text smt.Term) smt.Term {
	if !text.IsOperation() {
		return text
	}

	key := "named" + text.Text
	if known, found := prover.results[key]; found {
		return known.term
	}

	name := prover.freshVariable(smt.String)
	prover.assume([]smt.Term{smt.Equal(name, text)}, "the text an operation gets")
	prover.results[key] = scalarValue(name)

	return name
}

// position is the place in a text an index of slice names.
func (prover *prover) position(whole, index smt.Term, label string) smt.Term {
	position := prover.freshVariable(smt.Float)
	prover.assume(smt.PositionFacts(whole, index, position), label+": a position in a text")
	prover.define(smt.Equal(position, smt.ClampedPosition(whole, index)))

	return position
}

// bounds are the arguments of slice when they are numbers that are present.
func (call *textCallee) bounds() ([]smt.Term, bool) {
	bounds := make([]smt.Term, settings.EmptyLength, len(call.arguments))

	for position := range call.arguments {
		bound, found := call.argument(position, smt.Float)
		if !found {
			return nil, false
		}

		bounds = append(bounds, bound)
	}

	return bounds, true
}

// trim is text.trim().
func (prover *prover) trim(call *textCallee) value {
	key := "trim(" + call.text.Text + settings.CloseParenthesis
	if known, found := prover.results[key]; found {
		return known
	}

	before, result, after := prover.freshVariable(smt.String), prover.freshVariable(smt.String),
		prover.freshVariable(smt.String)
	prover.assume(smt.Trimmed(call.text, before, result, after),
		nodeText(prover.file, call.node)+": the text without white space at its ends")
	prover.results[key] = scalarValue(result)

	return prover.results[key]
}

// padStart is text.padStart(length, filler). A length or a filler that is not
// known gives a text that is not shorter than the source.
func (prover *prover) padStart(call *textCallee) value {
	filler, fillerKnown := smt.StringLiteral(settings.Space), true
	if len(call.arguments) > settings.SecondArgument {
		filler, fillerKnown = call.argument(settings.SecondArgument, smt.String)
	}

	length, lengthKnown := call.literal(settings.FirstArgument)
	if lengthKnown && fillerKnown && filler.IsTextLiteral() && length < settings.LongestPadding {
		// A length that is NaN is below no bound and is not known here.
		return scalarValue(smt.PaddedStart(prover.named(call.text), int(length), filler))
	}

	return prover.described(call.node, smt.String, "a text padded to a length or with a filler that is not known",
		func(result smt.Term) []smt.Term { return []smt.Term{smt.NotShorter(result, call.text)} })
}

// search is text.search(pattern): -1, or the position of the match, which is an
// integer up to the length of the text (ECMAScript, RegExp.prototype
// [ %Symbol.search% ]). Which one depends on the engine that runs the pattern.
func (prover *prover) search(call *textCallee) value {
	return prover.described(call.node, smt.Float, "an integer of at least -1 the regular expression engine finds",
		func(result smt.Term) []smt.Term {
			return []smt.Term{
				smt.IsSafeInteger(result),
				smt.Compare(settings.GreaterOrEqual, result, smt.Number(notFound)),
			}
		})
}

// template evaluates a template literal: its fixed parts and its substitutions
// as text, joined in order.
func (prover *prover) template(node *shimast.Node) value {
	expression := node.AsTemplateExpression()

	return prover.joinedTemplate(expression, func(part *shimast.Node) string { return part.Text() })
}

// The object and the name of the tag String.raw.
const (
	rawTag       = "raw"
	stringObject = "String"
)

// taggedTemplate evaluates String.raw`...`, which joins the source text of the
// fixed parts with the substitutions. Any other tag is a function that gets the
// values between the fixed parts as they are: nothing converts them to text.
func (prover *prover) taggedTemplate(node *shimast.Node) value {
	tagged := node.AsTaggedTemplateExpression()
	tag := skipOuter(tagged.Tag)

	if !prover.analyzer.isStringRaw(tag) {
		return prover.calledTag(node, tag)
	}

	defer prover.ranReplaced(node, tag)

	raw := func(part *shimast.Node) string { return rawText(nodeText(prover.file, part)) }

	if tagged.Template.Kind == shimast.KindNoSubstitutionTemplateLiteral {
		return scalarValue(smt.StringLiteral(raw(tagged.Template)))
	}

	return prover.joinedTemplate(tagged.Template.AsTemplateExpression(), raw)
}

// isStringRaw reports whether a tag is String.raw of the standard library.
func (analyzer *Analyzer) isStringRaw(tag *shimast.Node) bool {
	if tag.Kind != shimast.KindPropertyAccessExpression || tag.AsPropertyAccessExpression().Name().Text() != rawTag {
		return false
	}

	object := skipOuter(tag.Expression())

	return object.Kind == shimast.KindIdentifier && object.Text() == stringObject && analyzer.isGlobalLibrary(object)
}

// rawText is the raw text of a part of a template: its source between the
// delimiters (` or } before it, ` or ${ after it), where every line break is one
// line feed (ECMAScript, TemplateCharacters: TRV).
func rawText(source string) string {
	const opening, substitution = 1, "${"

	source = source[opening:]
	if inner, found := strings.CutSuffix(source, substitution); found {
		source = inner
	} else {
		source = strings.TrimSuffix(source, "`")
	}

	return strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(source)
}

// joinedTemplate joins the fixed parts of a template and its substitutions.
func (prover *prover) joinedTemplate(
	expression *shimast.TemplateExpression,
	fixed func(part *shimast.Node) string,
) value {
	// Every substitution has a fixed part after it.
	const partsOfSpan = 2

	spans := expression.TemplateSpans.Nodes
	parts := make([]smt.Term, settings.EmptyLength, singleArgument+partsOfSpan*len(spans))
	parts = append(parts, smt.StringLiteral(fixed(expression.Head)))

	for _, span := range spans {
		substitution := span.AsTemplateSpan().Expression
		current := prover.value(substitution)

		text, converted := prover.textOf(substitution, current)
		if !converted {
			text = prover.convertedText(substitution, current)
		}

		parts = append(parts, text, smt.StringLiteral(fixed(span.AsTemplateSpan().Literal)))
	}

	return scalarValue(smt.Joined(parts))
}

// calledTag is the call of a tag: the values between the fixed parts are its
// arguments after the first one, which is the array of the fixed parts. The
// prover does not know the result.
func (prover *prover) calledTag(node, tag *shimast.Node) value {
	if isMemberAccess(tag) {
		prover.receiverOf(tag)
	} else {
		prover.value(tag)
	}

	nodes := argumentsOf(node)
	nodes[settings.FirstElement] = node.AsTaggedTemplateExpression().Template

	arguments := slices.Concat([]value{unknownValue()}, prover.values(nodes[singleArgument:]))
	prover.recordCall(node, arguments)
	calleeName := nodeText(prover.file, tag)

	prover.obligateBorrowedDuring(node, calleeName, nil)

	if resolved := prover.analysedCallee(node, calleeName); resolved.declaration != nil {
		prover.obligateLent(prover.lendsNothing(tag, calleeName), resolved.declaration, calleeName, nodes, arguments)
	} else {
		prover.exposeUnanalysed(func() { prover.exposeArguments(arguments) })
	}

	prover.runsElsewhere(unseenRun())

	return prover.opaqueOf(node, nodeText(prover.file, node))
}

// convertedText is the text of a value the prover has no term for. The
// conversion of an object runs its toString, which can change any value.
func (prover *prover) convertedText(node *shimast.Node, current value) smt.Term {
	flags := prover.analyzer.checker.GetTypeAtLocation(node).Flags()
	if flags&shimchecker.TypeFlagsBigIntLike != noFlags {
		text := prover.opaqueValue(smt.String, nodeText(prover.file, node)+" as text").term
		prover.assume([]smt.Term{smt.IsNotEmpty(text)}, nodeText(prover.file, node)+" as text: never empty")

		return text
	}

	run := implicitRun{act: converts, value: node}
	if disturbed := prover.analyzer.disturbedByRun(run); disturbed.receiver.changed {
		// The function can write its this under a type without the conditions of the object.
		prover.exposeUnanalysed(func() { prover.exposeTo(anythingShape(), current) })
	}

	prover.runsImplicitly(node, run)

	return prover.opaqueValue(smt.String, nodeText(prover.file, node)+" as text").term
}
