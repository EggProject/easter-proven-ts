package analyze

import (
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/diagnostic"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// prove decides every part of the call graph and reports the calls whose end is
// not known.
func (proof *recursionProof) prove() {
	for _, whole := range proof.graph.inOrder {
		for _, part := range proof.graph.repeated(whole) {
			proof.provePart(part)
		}
	}

	proof.proveCalls()
}

// proveCalls reports each place with calls that are not decided once. A call that is part of another
// report hides nothing else that stands at the same place, as in list.map(work) with a function work
// of a package: its result is not known, and neither is the end of work.
func (proof *recursionProof) proveCalls() {
	calls := slices.DeleteFunc(slices.Clone(proof.graph.undecided), proof.isPartOfReport)

	for index, call := range calls {
		if index == settings.EmptyLength || calls[index-singleMember].site != call.site {
			proof.reportUndecided(calls[index:])
		}
	}
}

// isPartOfReport reports whether a call that nobody wrote, such as a conversion
// of what a package gives, stands around or inside of a call that is reported
// because it waits for the analysis of packages.
func (proof *recursionProof) isPartOfReport(call undecidedCall) bool {
	return call.waiting && call.reason == hiddenRun && slices.ContainsFunc(
		proof.graph.undecided, func(other undecidedCall) bool {
			return other.waiting && other.reason != hiddenRun && sourceFileOf(other.site) == sourceFileOf(call.site) &&
				(standsIn(other.site, call.site) || standsIn(call.site, other.site))
		},
	)
}

// standsIn reports whether the text of a node stands inside of the text of another one of
// the same file.
func standsIn(inner, outer *shimast.Node) bool {
	return inner.Pos() >= outer.Pos() && inner.End() <= outer.End()
}

// reportUndecided reports the first call of a list with all of its reasons.
func (proof *recursionProof) reportUndecided(calls []undecidedCall) {
	site := calls[settings.FirstElement].site
	file := sourceFileOf(site)
	report := diagnostic.UndecidedCallReport{
		Location: proof.analyzer.location(file, site), Function: codeName(proof.graph.runner(site)),
		Call: placeText(file, site), Reason: "", Waiting: true,
	}

	var reasons []string

	for _, call := range calls {
		if call.site != site {
			break
		}

		reasons = append(reasons, call.reason)
		report.Waiting = report.Waiting && call.waiting
	}

	report.Reason = strings.Join(reasons, "; ")
	proof.analyzer.report(file, site, diagnostic.Unproven, report.Format())
}

// placeText is the text of a place in one line: a call over several lines, such as
// one that gets a function, is named by the function that it calls.
func placeText(file *shimast.SourceFile, site *shimast.Node) string {
	line, _, isLonger := strings.Cut(nodeText(file, site), "\n")
	if !isLonger || site.Kind != shimast.KindCallExpression && site.Kind != shimast.KindNewExpression {
		return line
	}

	callee := placeText(file, site.Expression()) + "(...)"
	if site.Kind == shimast.KindNewExpression {
		return "new " + callee
	}

	return callee
}

// provePart proves that the calls between the codes of a part end, and reports each recursion
// of the part without a proof.
func (proof *recursionProof) provePart(part *recursivePart) {
	if ends, missing := proof.ends(part); !ends {
		proof.reportRecursions(part, missing)
	}
}

// ends proves the end first with the parameters at the same position, then with all pairs of
// parameters, then with the parts of a value that the calls walk along. When the last proof
// fails at one place of the program, it gives this place.
func (proof *recursionProof) ends(part *recursivePart) (bool, *obstacle) {
	if proof.falls(part) || !proof.readToEnd[part] && proof.givesBetween(part) {
		return true, nil
	}

	if proof.analyzer.structures.walksPage(part) {
		return true, nil
	}

	return proof.analyzer.structures.provesPart(part)
}

// falls reports whether a size of the parameters falls over every endless chain of the calls.
func (proof *recursionProof) falls(part *recursivePart) bool {
	return alwaysFalls(proof.changes(part, samePositions)) || alwaysFalls(proof.changes(part, everyPair)) ||
		endsByStates(proof.analyzer.structures.statesOf(part.runs), func() []*sizeChange {
			return proof.changes(part, everyPair)
		})
}

// reportRecursion reports one call of a part whose repetition is not proven to end, and gives
// the call that has the message.
func (proof *recursionProof) reportRecursion(part *recursivePart, first graphRun, missing *obstacle) graphRun {
	report := diagnostic.RecursionReport{
		Location: "", Function: codeName(first.from), Chain: part.chain(first), IsEndless: false, Repeated: "",
		Structure: "",
	}

	if missing != nil {
		report.Structure = proof.analyzer.structures.describe(missing)
	}

	site, code := first.site, diagnostic.Unproven

	if repeated := proof.repeated(part); repeated != nil {
		start := repeated.chain[settings.FirstElement]
		first, site, code = start, start.site, diagnostic.Disproved
		report.Function, report.Repeated, report.IsEndless = codeName(start.from), repeated.arguments, true
		report.Chain = []string{codeName(start.from)}

		for _, run := range repeated.chain {
			report.Chain = append(report.Chain, codeName(run.code))
		}
	}

	file := sourceFileOf(site)
	report.Location = proof.analyzer.location(file, site)
	proof.analyzer.report(file, site, code, report.Format())

	return first
}

// chain is a shortest chain of calls that starts with a call and leads back to its code.
func (part *recursivePart) chain(first graphRun) []string {
	cameFrom := part.shortestWays(first)

	names := []string{codeName(first.from)}
	for code := first.from; code != nil && code != first.code; code = cameFrom[code] {
		names = append(names, codeName(cameFrom[code]))
	}

	names = append(names, codeName(first.from))
	slices.Reverse(names)

	return names
}

// shortestWays says for the codes that a call reaches, up to the code that makes it, from
// which code the shortest chain comes.
func (part *recursivePart) shortestWays(first graphRun) map[*shimast.Node]*shimast.Node {
	cameFrom := map[*shimast.Node]*shimast.Node{}
	waiting := []*shimast.Node{first.code}
	seen := map[*shimast.Node]bool{first.code: true}

	for len(waiting) > settings.EmptyLength && !seen[first.from] {
		code := waiting[settings.FirstElement]
		waiting = waiting[singleMember:]

		for _, reached := range part.reachedFrom(code, seen) {
			cameFrom[reached] = code
			waiting = append(waiting, reached)
		}
	}

	return cameFrom
}

// reachedFrom are the codes of the part that a code can run and that were not seen before.
func (part *recursivePart) reachedFrom(code *shimast.Node, seen map[*shimast.Node]bool) []*shimast.Node {
	var reached []*shimast.Node

	for _, run := range part.runs {
		if run.from == code && !seen[run.code] {
			seen[run.code] = true
			reached = append(reached, run.code)
		}
	}

	return reached
}

// repeatedCall is a call that is reached again with the same arguments.
type repeatedCall struct {
	arguments string
	chain     []graphRun
}

// repeated finds a call that provably repeats itself for ever: a cycle of
// functions that read nothing but their parameters, and arguments with which each
// of them calls the next one and the last one calls the first one with the
// arguments that it started with. The first function is exported, so code outside
// of the project can make this call.
func (proof *recursionProof) repeated(part *recursivePart) *repeatedCall {
	for _, code := range part.codes {
		if !proof.isRepeatable(code) || !proof.analyzer.isExportedFunction(code) {
			continue
		}

		if found := proof.repeatedFrom(part, code, nil); found != nil {
			return found
		}
	}

	return nil
}

// repeatedFrom continues a chain of calls that starts at a function.
func (proof *recursionProof) repeatedFrom(part *recursivePart, start *shimast.Node, chain []graphRun) *repeatedCall {
	for _, run := range part.runs {
		if !proof.continues(start, chain, run) {
			continue
		}

		if found := proof.repeatedWith(part, start, append(slices.Clone(chain), run)); found != nil {
			return found
		}
	}

	return nil
}

// continues reports whether a call goes on with a chain of calls that starts at a
// function, without a function that is in it already.
func (proof *recursionProof) continues(start *shimast.Node, chain []graphRun, run graphRun) bool {
	last := start
	if len(chain) > settings.EmptyLength {
		last = chain[len(chain)-singleMember].code
	}

	return run.from == last && run.direct && proof.isRepeatable(run.code) &&
		!slices.ContainsFunc(chain, func(earlier graphRun) bool { return earlier.code == run.code })
}

// repeatedWith decides a chain that comes back to its start, and continues any other one.
func (proof *recursionProof) repeatedWith(part *recursivePart, start *shimast.Node, chain []graphRun) *repeatedCall {
	if chain[len(chain)-singleMember].code == start {
		return proof.repeats(chain)
	}

	if len(chain) < settings.RepeatedChainLimit {
		return proof.repeatedFrom(part, start, chain)
	}

	return nil
}

// isExportedFunction reports whether code outside of the project can call a function by a
// name that a module gives it.
func (analyzer *Analyzer) isExportedFunction(code *shimast.Node) bool {
	declaration := declarationOfFunction(code)

	return declaration != nil && declaration.Kind != shimast.KindMethodDeclaration &&
		analyzer.isVisibleOutside(declaration)
}

// repeats asks z3 for arguments with which a chain of calls comes back to its
// first function with the arguments that it started with.
func (proof *recursionProof) repeats(chain []graphRun) *repeatedCall {
	if slices.ContainsFunc(chain, proof.isReachedDifferently) || slices.ContainsFunc(chain, proof.reliesOnUnknown) {
		return nil
	}

	query := smt.Query{
		Declarations: nil, Hypotheses: nil, Goal: smt.BooleanLiteral(false), Observe: nil,
	}
	start := chain[settings.FirstElement].from

	for position := range chain {
		if !proof.addCall(&query, chain, position) {
			return nil
		}
	}

	query.Observe = proof.observed(start, proof.namesAt(chain, settings.FirstElement))

	result, solveError := proof.analyzer.solver.WithLimit(settings.DirectProofLimit).Check(&query)
	if solveError != nil || result.Status != smt.Disproved {
		return nil
	}

	return &repeatedCall{chain: chain, arguments: renderModel(result.Model, "")}
}

// observed are the parameters of a function whose values a counterexample shows.
func (proof *recursionProof) observed(start *shimast.Node, names map[string]smt.Term) []smt.Observed {
	parameters := parametersOf(start)
	observed := make([]smt.Observed, settings.EmptyLength, len(parameters))

	for index, parameter := range parameters {
		observed = append(observed, smt.Observed{
			Label: parameter.Name().Text(), Term: smt.Substitute(proof.entries[start][index].value.term, names),
		})
	}

	return observed
}

// addCall adds what holds at one call of a chain, and that its arguments are the values
// with which the next call starts. It reports whether all of them are plain values.
func (proof *recursionProof) addCall(query *smt.Query, chain []graphRun, position int) bool {
	run := chain[position]
	call := proof.calls[run.site][settings.FirstElement]
	names := proof.namesAt(chain, position)
	next := proof.namesAt(chain, (position+singleMember)%len(chain))

	for _, declaration := range call.prover.declarations {
		query.Declarations = append(query.Declarations, smt.Declaration{
			Name: names[declaration.Name].Text, Sort: declaration.Sort,
		})
	}

	for _, hypothesis := range slices.Concat(call.prover.hypothesesAt(call.known, nil), call.path) {
		query.Hypotheses = append(query.Hypotheses, smt.Substitute(hypothesis, names))
	}

	for index, argument := range call.arguments {
		entry := proof.entries[run.code][index]
		if !argument.value.isScalar() || !entry.value.isScalar() {
			return false
		}

		query.Hypotheses = append(query.Hypotheses, smt.Equal(
			smt.Substitute(argument.value.term, names), smt.Substitute(entry.value.term, next),
		))
	}

	return true
}

// namesAt are the names of the constants of the function that makes a call of a chain.
func (proof *recursionProof) namesAt(chain []graphRun, position int) map[string]smt.Term {
	return renamedTerms(proof.calls[chain[position].site][settings.FirstElement].prover.declarations, position)
}

// isReachedDifferently reports whether the provers did not reach a call exactly once, with
// one argument for each parameter. A call behind a return is never reached.
func (proof *recursionProof) isReachedDifferently(run graphRun) bool {
	calls := proof.calls[run.site]

	return len(calls) != singleMember ||
		len(calls[settings.FirstElement].arguments) != len(proof.entries[run.code])
}

// reliesOnUnknown reports whether a call, or one of its arguments, depends on a value of which the
// prover knows only the type, such as the result of a call. The solver can give such a value one
// that it never has.
func (proof *recursionProof) reliesOnUnknown(run graphRun) bool {
	call := proof.calls[run.site][settings.FirstElement]

	return slices.ContainsFunc(append(slices.Clone(call.arguments), proof.entries[run.from]...),
		func(given sizedValue) bool {
			return len(call.prover.unknownValues(&question{
				replacements: nil, known: call.known, path: call.path, observe: nil, goal: smt.BooleanLiteral(true),
				shown: given.value.term, limit: settings.DirectProofLimit,
			})) > settings.EmptyLength
		})
}

// renamedTerms gives the constants of the prover at a position of a chain names of
// their own.
func renamedTerms(declarations []smt.Declaration, position int) map[string]smt.Term {
	names := map[string]smt.Term{}
	for _, declaration := range declarations {
		names[declaration.Name] = smt.Variable(
			"repeated"+strings.Repeat("next", position)+declaration.Name, declaration.Sort,
		)
	}

	return names
}

// isRepeatable reports whether a function does the same thing for the same
// arguments: every parameter is a number, a text or a boolean, the body reads
// nothing but them and its own constants, and it calls nothing but the functions
// of its part. Then nothing can change between two calls, and nothing before the
// next call can throw or leave.
func (proof *recursionProof) isRepeatable(code *shimast.Node) bool {
	if !isCode(code) || isAsync(code) || isGenerator(code) || isClass(code.Parent) {
		return false
	}

	if len(proof.entries[code]) != len(parametersOf(code)) ||
		slices.ContainsFunc(proof.entries[code], func(entry sizedValue) bool {
			return !entry.value.isScalar() || entry.value.mayBeAbsent()
		}) {
		return false
	}

	return proof.readsOnlyItself(code, code.Body())
}

// readsOnlyItself reports whether code of a function has only syntax that reads
// its parameters and constants, computes with them and calls its own part.
func (proof *recursionProof) readsOnlyItself(code, node *shimast.Node) bool {
	if isTypeNode(node) {
		return true
	}

	switch node.Kind {
	case shimast.KindIdentifier:
		return proof.isOwnConstant(code, node)
	case shimast.KindBlock, shimast.KindReturnStatement, shimast.KindIfStatement, shimast.KindVariableStatement,
		shimast.KindVariableDeclarationList, shimast.KindVariableDeclaration, shimast.KindExpressionStatement,
		shimast.KindEmptyStatement, shimast.KindParenthesizedExpression, shimast.KindAsExpression,
		shimast.KindSatisfiesExpression, shimast.KindNonNullExpression, shimast.KindConditionalExpression,
		shimast.KindPrefixUnaryExpression, shimast.KindStringLiteral, shimast.KindNumericLiteral,
		shimast.KindNoSubstitutionTemplateLiteral, shimast.KindTrueKeyword, shimast.KindFalseKeyword,
		shimast.KindQuestionToken, shimast.KindColonToken:
		return proof.hasOnlyOwnParts(code, node)
	case shimast.KindBinaryExpression:
		return onlyCalculates(node.AsBinaryExpression().OperatorToken.Kind) &&
			proof.readsOnlyItself(code, node.AsBinaryExpression().Left) &&
			proof.readsOnlyItself(code, node.AsBinaryExpression().Right)
	case shimast.KindCallExpression:
		return proof.callsOwnPart(code, node) &&
			!slices.ContainsFunc(node.Arguments(), func(argument *shimast.Node) bool {
				return !proof.readsOnlyItself(code, argument)
			})
	default:
		return false
	}
}

// hasOnlyOwnParts is readsOnlyItself for every part of a node.
func (proof *recursionProof) hasOnlyOwnParts(code, node *shimast.Node) bool {
	only := true

	node.ForEachChild(func(child *shimast.Node) bool {
		only = only && proof.readsOnlyItself(code, child)

		return !only
	})

	return only
}

// onlyCalculates reports whether an operator with two operands neither writes nor reads
// an object.
func onlyCalculates(operator shimast.Kind) bool {
	return !isAssignmentOperator(operator) && operator != shimast.KindInstanceOfKeyword &&
		operator != shimast.KindInKeyword
}

// callsOwnPart reports whether a call of a function runs only functions of its own part,
// and one of them with its arguments.
func (proof *recursionProof) callsOwnPart(code, call *shimast.Node) bool {
	runs := proof.graph.runsOf(code)

	return slices.ContainsFunc(runs, func(run graphRun) bool { return run.site == call && run.direct }) &&
		!slices.ContainsFunc(runs, func(run graphRun) bool {
			return run.site == call && proof.graph.component(run.code) != proof.graph.component(code)
		})
}

// isOwnConstant reports whether a name is a parameter or a constant of a
// function that nothing assigns.
func (proof *recursionProof) isOwnConstant(code, name *shimast.Node) bool {
	symbol := proof.analyzer.checker.GetSymbolAtLocation(name)
	if symbol == nil || symbol.ValueDeclaration() == nil {
		return false
	}

	declaration := symbol.ValueDeclaration()
	if declaration.Kind == shimast.KindParameter {
		return declaration.Parent == code && !proof.analyzer.assignedNames(code.Body())[name.Text()]
	}

	return declaration.Kind == shimast.KindVariableDeclaration && nearestFunction(declaration) == code &&
		declaration.Parent.Flags&shimast.NodeFlagsConst != noFlags
}
