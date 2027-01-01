package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// implicitAct is what the language does with a value when it can run code that
// no call shows.
type implicitAct int

const (
	// stepsThrough gets the iterator of a value and steps through it.
	stepsThrough implicitAct = iota
	// converts makes a number, a text or a key of a value.
	converts
	// readsFields reads every field of a value.
	readsFields
	// readsMember reads the member that the value, a member access, names.
	readsMember
	// readsGlobal reads the variable that the value, an identifier, names.
	readsGlobal
	// testsInstance asks the right side of the value, an instanceof expression.
	testsInstance
	// asksKeys asks a value for its keys, which only a Proxy answers itself.
	asksKeys
)

// implicitRun is one act and the value it runs for.
type implicitRun struct {
	value *shimast.Node
	act   implicitAct
}

// implicitForms is the one list of the forms that run code without a call, with
// what each of them does after its parts were evaluated. The prover, the
// ownership rules and the reader of the values a function keeps apart all take
// it from here, so that none of them can miss a form. Four things are no part of
// it, because what they do depends on a second value or on the end of a block:
// a write (accessed), a pattern (patternRuns), using (disposal) and await
// (settlingFunctions).
func (analyzer *Analyzer) implicitForms() map[shimast.Kind]func(node *shimast.Node) []implicitRun {
	operand := func(act implicitAct) func(node *shimast.Node) []implicitRun {
		return func(node *shimast.Node) []implicitRun { return []implicitRun{{act: act, value: node.Expression()}} }
	}
	itself := func(act implicitAct) func(node *shimast.Node) []implicitRun {
		return func(node *shimast.Node) []implicitRun { return []implicitRun{{act: act, value: node}} }
	}

	return map[shimast.Kind]func(node *shimast.Node) []implicitRun{
		shimast.KindIdentifier:               itself(readsGlobal),
		shimast.KindSpreadElement:            operand(stepsThrough),
		shimast.KindForOfStatement:           operand(stepsThrough),
		shimast.KindForInStatement:           operand(asksKeys),
		shimast.KindSpreadAssignment:         operand(readsFields),
		shimast.KindJsxSpreadAttribute:       operand(readsFields),
		shimast.KindComputedPropertyName:     operand(converts),
		shimast.KindPropertyAccessExpression: itself(readsMember),
		shimast.KindElementAccessExpression: func(node *shimast.Node) []implicitRun {
			return []implicitRun{
				{act: converts, value: node.AsElementAccessExpression().ArgumentExpression},
				{act: readsMember, value: node},
			}
		},
		shimast.KindTemplateExpression: func(node *shimast.Node) []implicitRun {
			return eachRun(converts, templateValues(node)...)
		},
		shimast.KindPrefixUnaryExpression:  convertedOperand,
		shimast.KindPostfixUnaryExpression: convertedOperand,
		shimast.KindBinaryExpression: func(node *shimast.Node) []implicitRun {
			return analyzer.operatorRuns(node.AsBinaryExpression())
		},
		shimast.KindYieldExpression: func(node *shimast.Node) []implicitRun {
			if node.AsYieldExpression().AsteriskToken == nil {
				return nil
			}

			return eachRun(stepsThrough, node.AsYieldExpression().Expression)
		},
	}
}

func eachRun(act implicitAct, values ...*shimast.Node) []implicitRun {
	runs := make([]implicitRun, settings.EmptyLength, len(values))
	for _, value := range values {
		runs = append(runs, implicitRun{act: act, value: value})
	}

	return runs
}

// implicitRuns is what evaluating a node runs without a call, apart from what
// its parts run.
func (analyzer *Analyzer) implicitRuns(node *shimast.Node) []implicitRun {
	if analyzer.implicit == nil {
		analyzer.implicit = analyzer.implicitForms()
	}

	if runs, found := analyzer.implicit[node.Kind]; found {
		return runs(node)
	}

	return nil
}

// convertedOperand is what a unary operator runs: every one but ! makes a
// number of its operand.
func convertedOperand(node *shimast.Node) []implicitRun {
	if node.Kind == shimast.KindPrefixUnaryExpression &&
		node.AsPrefixUnaryExpression().Operator == shimast.KindExclamationToken {
		return nil
	}

	return eachRun(converts, unaryOperand(node))
}

// operatorRuns is what a binary operator runs: in converts its left side to a
// name, and instanceof asks the right side.
func (analyzer *Analyzer) operatorRuns(expression *shimast.BinaryExpression) []implicitRun {
	switch {
	case expression.OperatorToken.Kind == shimast.KindInKeyword:
		return append(eachRun(converts, expression.Left), eachRun(asksKeys, expression.Right)...)
	case expression.OperatorToken.Kind == shimast.KindInstanceOfKeyword:
		return eachRun(testsInstance, expression.AsNode())
	case analyzer.convertsOperands(expression):
		return eachRun(converts, expression.Left, expression.Right)
	default:
		return nil
	}
}

// disturbedByRun is what the code of the project does that an act runs. For a
// member it is known only by its name (accessorEffects).
func (analyzer *Analyzer) disturbedByRun(run implicitRun) disturbance {
	value := []*shimast.Node{run.value}

	switch run.act {
	case stepsThrough:
		return analyzer.disturbedByIteration(run.value)
	case converts:
		return analyzer.disturbedByLibrary(value, convertedMember)
	case readsFields:
		return analyzer.disturbedByLibrary(value, analyzer.unnamedMembers(run.value, getterMember))
	case readsGlobal:
		return analyzer.disturbedByGlobal(run.value)
	case testsInstance:
		tested := run.value.AsBinaryExpression()

		return analyzer.disturbedByLibrary([]*shimast.Node{tested.Left, tested.Right}, instanceMember)
	case asksKeys:
		return analyzer.disturbedByLibrary(value, proxyMember)
	case readsMember:
		return analyzer.disturbedByMember(run.value)
	default:
		return anyDisturbance()
	}
}

// disturbedByMember is what reading a member runs.
func (analyzer *Analyzer) disturbedByMember(access *shimast.Node) disturbance {
	name, known := analyzer.accessedName(access)
	if !known {
		return analyzer.disturbedByLibrary(
			[]*shimast.Node{access.Expression()}, analyzer.membersBehind(access, getterMember))
	}

	if effects := analyzer.accessorEffects(access, name, getterMember); effects != nil {
		return effects.disturbed
	}

	return noDisturbance()
}

// implicitCode applies what evaluating a node runs without a call.
func (walker *ownershipWalker) implicitCode(node *shimast.Node) {
	for _, run := range walker.analyzer.implicitRuns(node) {
		switch run.act {
		case stepsThrough:
			walker.iterated(run.value)
		case converts:
			walker.converted(run.value)
		case readsFields:
			walker.readFields(run.value)
		case readsMember:
			walker.accessed(run.value, getterMember, nil)
		case testsInstance:
			walker.runsUnseen(run)
			walker.testedInstance(run.value.AsBinaryExpression())
		case readsGlobal, asksKeys:
			walker.runsUnseen(run)
		default:
			walker.unanalysedCall()
		}
	}
}

// runsUnseen records in a summary code that no value shows.
func (walker *ownershipWalker) runsUnseen(run implicitRun) {
	if walker.summary == nil {
		return
	}

	if disturbed := walker.analyzer.disturbedByRun(run); !disturbed.changesNothing() {
		walker.unanalysedCall()
	}
}

// implicitCode applies what evaluating a node runs without a call.
func (reader *groupReader) implicitCode(node *shimast.Node) {
	for _, run := range reader.analyzer.implicitRuns(node) {
		switch run.act {
		case stepsThrough:
			reader.iterated(run.value)
			reader.implicitly(reader.groupOf(run.value), reader.analyzer.iterationFunctions(run.value))
		case converts:
			reader.converted(run.value)
		case readsFields:
			reader.readsFields(run.value)
		case readsMember:
			reader.accessor(run.value, getterMember)
		case testsInstance:
			reader.testedInstance(run.value.AsBinaryExpression())
		case asksKeys:
			reader.ranByLibrary([]*shimast.Node{run.value}, proxyMember)
		case readsGlobal:
			reader.readsGlobal(run.value)
		default:
			reader.unseen()
		}
	}
}

func (reader *groupReader) readsGlobal(name *shimast.Node) {
	disturbed := reader.analyzer.disturbedByGlobal(name)
	reader.others = reader.others || disturbed.others
	reader.throws = reader.throws || disturbed.throws
}

// implicitRun applies what evaluating an expression, or a part of a literal or
// of a call, runs without a call. That code can change what other references
// see, like a call, and it runs before the part that is written after it.
func (prover *prover) implicitRun(node *shimast.Node) {
	if !prover.analyzer.ownership {
		return
	}

	if node.Kind == shimast.KindTemplateExpression {
		// Each value is converted before the next one is evaluated (convertedText).
		return
	}

	for _, run := range prover.analyzer.implicitRuns(node) {
		prover.runsImplicitly(node, run)
	}
}

func (prover *prover) runsImplicitly(node *shimast.Node, run implicitRun) {
	disturbed := prover.analyzer.disturbedByRun(run)
	if disturbed.changesNothing() && !disturbed.throws {
		return
	}

	if node.Kind == shimast.KindForOfStatement || node.Kind == shimast.KindForInStatement {
		node = node.Expression()
	}

	prover.obligateBorrowedDuring(node, nodeText(prover.file, node), prover.analyzer.effectsOfRun(run))

	switch {
	case disturbed.changesNothing():
	case run.act == readsMember:
		// A getter that the object has from its prototype gets the object itself.
		prover.startsRun(prover.epoch, prover.runOfImplicit(run))
	default:
		prover.runsElsewhere(prover.runOfImplicit(run))
	}
}

// effectsOfRun is what the getters under a name do that an act reads, or nil for another act.
func (analyzer *Analyzer) effectsOfRun(run implicitRun) *functionEffects {
	if run.act != readsMember {
		return nil
	}

	name, known := analyzer.accessedName(run.value)
	if !known {
		return nil
	}

	return analyzer.accessorEffects(run.value, name, getterMember)
}

// testedInstance gives the left side of an instanceof expression to Symbol.hasInstance of the right
// side, like a call. The type of the right side does not show every function that can stand there,
// so each one of the project that changes its argument counts.
func (prover *prover) testedInstance(expression *shimast.BinaryExpression, tested value) {
	analyzer := prover.analyzer
	if expression.OperatorToken.Kind != shimast.KindInstanceOfKeyword || !analyzer.ownership {
		return
	}

	shown := analyzer.resolvedDeclaration(expression.AsNode())
	prover.obligateTested(expression, shown, tested)

	for _, member := range analyzer.testersOf(expression.Right, analyzer.askingTesters()) {
		if tester := testerOf(member); tester != shown {
			prover.obligateTested(expression, tester, tested)
		}

		prover.exposeTested(member, tested)
	}
}

// testersOf are those of some functions behind Symbol.hasInstance that can test for a class. For a
// class of the library that is a trap of a Proxy, or a function that the project can put into an
// object of the library. For a class
// of the project whose bases are known it is every one but the members of the other classes.
func (analyzer *Analyzer) testersOf(class *shimast.Node, testers []memberFunction) []memberFunction {
	own, known := analyzer.knownLine(class)
	if !known {
		return testers
	}

	index := analyzer.memberIndex()

	return slices.DeleteFunc(slices.Clone(testers), func(member memberFunction) bool {
		return testerOf(member) != nil && !index.reachesLibrary(member) &&
			(len(own) == settings.EmptyLength || isMemberOfOther(member, own))
	})
}

// knownLine are the classes of the project from the one that an expression names to its last base:
// none for a class of the library. It is not known when another class can stand in one of these
// places, because instanceof finds Symbol.hasInstance of a base too.
func (analyzer *Analyzer) knownLine(class *shimast.Node) ([]*shimast.Node, bool) {
	var line []*shimast.Node

	for class != nil && !analyzer.namesLibraryClass(analyzer.standsFor(class)) {
		own := analyzer.projectClass(class)
		if own == nil || slices.Contains(line, own) || hasDecorator(own) || analyzer.canGetPrototype(own) {
			return nil, false
		}

		line = append(line, own)
		class = extendedBy(own)
	}

	return line, true
}

// canGetPrototype reports whether a write under a name that is not known, which can be __proto__,
// can give a class another prototype.
func (analyzer *Analyzer) canGetPrototype(class *shimast.Node) bool {
	return slices.ContainsFunc(analyzer.memberIndex().functions[memberKey{name: anyName, kind: calledMember}],
		func(member memberFunction) bool { return member.unnamed && analyzer.canBeWrittenInto(member, class) })
}

// isMemberOfOther reports whether a function is written into a class as its member that is none of
// some classes. One that the project puts into an object later is none, whatever it is written in.
func isMemberOfOther(member memberFunction, classes []*shimast.Node) bool {
	other := classOfMember(member.declaration)

	return other != nil && !slices.Contains(classes, other) &&
		member.into == nil && member.object == nil && !member.written
}

// askingTesters are the functions behind Symbol.hasInstance that do more with a value than to read
// it, or that ask it for a condition. They are the same for every test.
func (analyzer *Analyzer) askingTesters() []memberFunction {
	index := analyzer.memberIndex()
	if index.testers == nil {
		index.testers = slices.DeleteFunc(slices.Clone(analyzer.instanceTests()), func(member memberFunction) bool {
			return !analyzer.keepsTested(member) && !analyzer.hasConditions(analyzer.askedShape(testerOf(member)))
		})
	}

	return index.testers
}

// testerOf is the function whose first parameter gets the tested value, or nil. The first
// parameter of a trap is the target of the Proxy.
func testerOf(member memberFunction) *shimast.Node {
	if member.trap {
		return nil
	}

	return member.declaration
}

// exposeTested gives a tested value to one function that can test it, when that does not only read.
func (prover *prover) exposeTested(member memberFunction, tested value) {
	if prover.analyzer.keepsTested(member) {
		prover.exposeTo(prover.analyzer.testedShape(testerOf(member)), tested)
	}
}

// resolvedDeclaration is the declaration that TypeScript finds for what an expression calls, or nil.
func (analyzer *Analyzer) resolvedDeclaration(node *shimast.Node) *shimast.Node {
	signature := analyzer.checker.GetResolvedSignature(node)
	if signature == nil {
		return nil
	}

	return signature.Declaration()
}

// keepsTested reports whether a function that instanceof runs does more with the value that it
// tests than to read it.
func (analyzer *Analyzer) keepsTested(member memberFunction) bool {
	disturbed := analyzer.effectsBehind(member).disturbed
	given := disturbed.at(settings.FirstElement)

	return given.changed || given.held || given.asserted
}

// obligateTested records the obligation that a tested value has the type of the parameter.
func (prover *prover) obligateTested(expression *shimast.BinaryExpression, declaration *shimast.Node, tested value) {
	if declaration == nil || !prover.analyzer.isProjectFile(sourceFileOf(declaration)) ||
		!hasParameter(declaration) {
		return
	}

	asked := prover.analyzer.askedShape(declaration)
	if prover.analyzer.asksNothing(declaration, asked) {
		return
	}

	name := declarationName(argumentParameters(declaration)[settings.FirstElement])
	prover.obligateParts(asked, tested, place{
		node: expression.Left,
		target: target(argumentPrefix+name, ofCallee+nodeText(prover.file, expression.Right)+"[Symbol.hasInstance]",
			passesPrefix+name, equalsText),
		path: "", condition: nil, optional: false, written: false,
	})
}

// hasParameter reports whether a function gets an argument.
func hasParameter(declaration *shimast.Node) bool {
	return shimast.IsFunctionLike(declaration) && len(argumentParameters(declaration)) > settings.EmptyLength
}

// askedShape is the type that a function asks of the value that instanceof tests. A type parameter
// asks for its constraint, because the body knows no more of it.
func (analyzer *Analyzer) askedShape(declaration *shimast.Node) *shape {
	if declaration == nil || !hasParameter(declaration) ||
		argumentParameters(declaration)[settings.FirstElement].Type() == nil {
		return anythingShape()
	}

	return analyzer.argumentShape(argumentParameters(declaration)[settings.FirstElement])
}

// asksNothing reports whether the type that a function with a type parameter asks has no condition.
func (analyzer *Analyzer) asksNothing(declaration *shimast.Node, asked *shape) bool {
	typeNode := argumentParameters(declaration)[settings.FirstElement].Type()

	return typeNode != nil && analyzer.isOpen(typeNode) && !analyzer.hasConditions(asked)
}

// testedShape is the type under which a function gets the value that instanceof tests. One that
// nobody knows, or whose type arguments are not known, gets anything.
func (analyzer *Analyzer) testedShape(declaration *shimast.Node) *shape {
	asked := analyzer.askedShape(declaration)
	if declaration == nil || !hasParameter(declaration) {
		return asked
	}

	typeNode := argumentParameters(declaration)[settings.FirstElement].Type()
	if typeNode != nil && analyzer.isOpen(typeNode) {
		return newShape(shapeUnsupported, nodeText(sourceFileOf(typeNode), typeNode))
	}

	return asked
}

// implicitName evaluates a computed name, which is converted to a key before the
// value behind it is evaluated.
func (prover *prover) implicitName(name *shimast.Node) {
	if name != nil && name.Kind == shimast.KindComputedPropertyName {
		prover.value(name.Expression())
		prover.implicitRun(name)
	}
}

// patternRun applies what reading a value into a pattern runs. A default value
// and a key in the pattern are evaluated between the parts that are read, so that
// code runs before them and after them.
func (prover *prover) patternRun(pattern *shimast.Node) {
	if prover.analyzer.ownership && prover.analyzer.patternRuns(pattern) {
		prover.obligateBorrowedDuring(pattern, nodeText(prover.file, pattern), nil)
		prover.runsElsewhere(unseenRun())
	}
}
