package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/diagnostic"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// calleeOf is the function a call, a new expression or a tagged template
// runs.
func calleeOf(node *shimast.Node) *shimast.Node {
	if node.Kind == shimast.KindTaggedTemplateExpression {
		return skipOuter(node.AsTaggedTemplateExpression().Tag)
	}

	return skipOuter(node.Expression())
}

// accessed applies what reading or writing a member runs when a getter or a
// setter of the project can be behind its name. stored is the value a setter
// gets, or nil.
func (walker *ownershipWalker) accessed(node *shimast.Node, kind memberKind, stored *shimast.Node) {
	object := node.Expression()

	if name, known := walker.analyzer.accessedName(node); !known {
		walker.unnamedAccess(node, kind)
	} else if effects := walker.analyzer.accessorEffects(node, name, kind); effects == nil {
		return
	} else {
		walker.runs(effects)
	}

	functions := walker.analyzer.accessorFunctions(node, kind)
	walker.implicitly(object, functions, nodeText(walker.file, node))

	if stored != nil {
		walker.givenToSetter(node, stored, functions)
	}
}

// unnamedAccess handles a member whose name is not written there: every
// accessor of the project can be behind it.
func (walker *ownershipWalker) unnamedAccess(access *shimast.Node, kind memberKind) {
	if walker.analyzer.libraryRuns([]*shimast.Node{access.Expression()}, walker.analyzer.membersBehind(access, kind)) {
		walker.unanalysedCall()
	}
}

// implicitly applies what functions that run without a call do with the
// object they belong to, like a call of them. what names in messages what runs
// them.
func (walker *ownershipWalker) implicitly(object *shimast.Node, functions []memberFunction, what string) {
	walker.implicitlyHeld(object, walker.containerHolders(object), functions, what)
}

func (walker *ownershipWalker) implicitlyHeld(
	node *shimast.Node, holders []*holder, functions []memberFunction, what string,
) {
	if len(functions) == settings.EmptyLength || len(holders) == settings.EmptyLength {
		return
	}

	effect := walker.analyzer.implicitEffect(functions)
	// The object a getter returns, or a part of it, is what the expression gives.
	effect.kept = effect.escaped

	walker.applyEffect(node, &lentArgument{
		node: node, declared: nil, parameter: thisKeyword, holders: holders, effect: effect,
		callback: false, callbackChanges: false, readonly: false, promised: false,
		into: "parameter " + thisKeyword + " of " + what,
	})
}

// givenToSetter gives a value to the setters that can be behind a member.
func (walker *ownershipWalker) givenToSetter(node, stored *shimast.Node, functions []memberFunction) {
	effect := noEffect()

	for _, member := range functions {
		effect = effect.joined(walker.analyzer.effectsBehind(member).at(settings.FirstElement))
	}

	walker.applyEffect(node, &lentArgument{
		node: stored, declared: walker.analyzer.writtenType(node), parameter: "", holders: walker.holdersOf(stored),
		effect: effect, callback: false, callbackChanges: false, readonly: false, promised: false,
		into: "the setter " + nodeText(walker.file, node),
	})
}

// membersBehind are the accessors that can be behind an element access whose
// key is not known. A number names an element of an array.
func (analyzer *Analyzer) membersBehind(access *shimast.Node, kind memberKind) memberKind {
	if kind == getterMember && analyzer.isPosition(access) &&
		!analyzer.hidesType(access.AsElementAccessExpression().ArgumentExpression) {
		return elementsMember
	}

	return analyzer.unnamedMembers(access.Expression(), kind)
}

// unnamedMembers are the accessors that can be behind a member whose name is
// not known.
func (analyzer *Analyzer) unnamedMembers(object *shimast.Node, kind memberKind) memberKind {
	switch {
	case kind == setterMember:
		return writeMember
	case analyzer.isArrayLikeNode(object):
		return listMember
	default:
		return readMember
	}
}

// libraryRuns reports whether the language or the standard library can run code
// of the project for some values that changes something.
func (analyzer *Analyzer) libraryRuns(values []*shimast.Node, kinds ...memberKind) bool {
	disturbed := analyzer.disturbedByLibrary(values, kinds...)

	return !disturbed.changesNothing()
}

func (analyzer *Analyzer) isArrayLikeNode(node *shimast.Node) bool {
	current := analyzer.checker.GetTypeAtLocation(node)

	return current != nil && analyzer.isArrayLike(current)
}

// converted handles values that are converted to a number or a string, which
// runs valueOf, toString or Symbol.toPrimitive of an object.
func (walker *ownershipWalker) converted(values ...*shimast.Node) {
	if walker.summary != nil && walker.analyzer.conversionRuns(values...) {
		walker.unanalysedCall()
	}

	for _, value := range values {
		walker.implicitly(value, walker.analyzer.conversionFunctions(value),
			"the conversion of "+nodeText(walker.file, value))
	}
}

// testedInstance handles a value that instanceof tests, which
// Symbol.hasInstance of the class gets as its argument.
func (walker *ownershipWalker) testedInstance(expression *shimast.BinaryExpression) {
	effect := noEffect()

	for _, member := range walker.analyzer.instanceTests(expression.Right) {
		effect = effect.joined(walker.analyzer.effectsBehind(member).at(settings.FirstElement))
	}

	walker.applyEffect(expression.AsNode(), &lentArgument{
		node: expression.Left, declared: nil, parameter: "", holders: walker.holdersOf(expression.Left),
		effect: effect, callback: false, callbackChanges: false, readonly: false, promised: false,
		into: "the test " + nodeText(walker.file, expression.AsNode()),
	})
}

// instanceTests are the functions of the project that instanceof can run for a
// class.
func (analyzer *Analyzer) instanceTests(class *shimast.Node) []memberFunction {
	return analyzer.fitting(memberKey{name: symbolNameSign + "hasInstance", kind: calledMember},
		analyzer.checker.GetTypeAtLocation(class))
}

// conversionRuns reports whether converting one of the values to a number or
// a string can run code of the project that changes something.
func (analyzer *Analyzer) conversionRuns(values ...*shimast.Node) bool {
	return analyzer.libraryRuns(values, convertedMember)
}

// convertsOperands reports whether an operator converts objects to numbers
// or strings. A comparison with null or undefined converts nothing
// (ECMAScript, IsLooselyEqual).
func (analyzer *Analyzer) convertsOperands(expression *shimast.BinaryExpression) bool {
	switch operator := expression.OperatorToken.Kind; operator {
	case shimast.KindEqualsEqualsToken, shimast.KindExclamationEqualsToken:
		return !analyzer.isWrittenNullish(expression.Left) && !analyzer.isWrittenNullish(expression.Right)
	case shimast.KindEqualsEqualsEqualsToken, shimast.KindExclamationEqualsEqualsToken, shimast.KindInKeyword,
		shimast.KindInstanceOfKeyword:
		return false
	default:
		return !givesRight(operator) && !givesEither(operator)
	}
}

// isWrittenNullish reports whether an expression is written as null or
// undefined. A type is no proof of it: an assertion gives any type.
func (analyzer *Analyzer) isWrittenNullish(node *shimast.Node) bool {
	node = skipOuter(node)
	if node.Kind != shimast.KindIdentifier || node.Text() != undefinedText {
		return node.Kind == shimast.KindNullKeyword
	}

	symbol := analyzer.checker.GetSymbolAtLocation(node)

	return symbol == nil || symbol.ValueDeclaration() == nil
}

func templateValues(template *shimast.Node) []*shimast.Node {
	spans := template.AsTemplateExpression().TemplateSpans.Nodes
	values := make([]*shimast.Node, settings.EmptyLength, len(spans))

	for _, span := range spans {
		values = append(values, span.Expression())
	}

	return values
}

// iterated handles a value that is iterated, which runs its Symbol.iterator:
// code of the project unless the type comes from outside it.
func (walker *ownershipWalker) iterated(value *shimast.Node) {
	if walker.summary != nil && walker.analyzer.iterationRuns(value) {
		walker.unanalysedCall()
	}

	walker.implicitly(value, walker.analyzer.iterationFunctions(value),
		"the iterator of "+nodeText(walker.file, value))
}

// iterationRuns reports whether iterating a value can run code of the
// project that changes something.
func (analyzer *Analyzer) iterationRuns(value *shimast.Node) bool {
	disturbed := analyzer.disturbedByIteration(value)

	return !disturbed.changesNothing()
}

// disturbedByIteration is what the iterator of a value does. The type of a
// value that has no iterator of the library does not show which one it has: it
// can be a generator, whose functions stand under no name.
func (analyzer *Analyzer) disturbedByIteration(value *shimast.Node) disturbance {
	if !analyzer.iteratesOutside(analyzer.checker.GetTypeAtLocation(value)) && !analyzer.madeByIterable(value) ||
		analyzer.canBeObject(value) && analyzer.memberIndex().disguised && analyzer.memberIndex().generates {
		return anyDisturbance()
	}

	return analyzer.disturbedByIterator([]*shimast.Node{value})
}

// madeByIterable reports whether a value is what a method of a collection of
// the library gives (values.entries()). The type of such an iterator is no
// proof: a generator of the project can have it, too.
func (analyzer *Analyzer) madeByIterable(value *shimast.Node) bool {
	value = skipOuter(value)
	if value.Kind != shimast.KindCallExpression || !analyzer.declaredInStandardLibrary(value) {
		return false
	}

	function := standardFunctionOf(analyzer.checker.GetResolvedSignature(value).Declaration())

	return analyzer.namesLibrary(calleeOf(value)) && !analyzer.methodOverridden(function.name) &&
		slices.Contains([]string{"entries", "keys", "values", "matchAll", iteratorSymbol}, function.name)
}

// disturbedByIterator is what the iterators do that the names of the project
// show. A step changes the iterator, which is the value itself, or holds it,
// only when a function that makes one can return it.
func (analyzer *Analyzer) disturbedByIterator(values []*shimast.Node) disturbance {
	result := analyzer.disturbedByLibrary(values, iteratorMember, elementsMember)
	step := analyzer.disturbedByLibrary(values, nextMember)

	if !analyzer.iteratesItself() {
		step = step.withoutValues()
	}

	return result.joined(&step)
}

// iteratesItself reports whether a step the project wrote can run on an object
// that is its own iterator: a function of the project returned it, or it has
// the iterator of the library (Iterator.prototype), which returns its object. A
// generator returns a new object with the steps of the language, so no such
// step runs on it, unless the project puts one there.
func (analyzer *Analyzer) iteratesItself() bool {
	index := analyzer.memberIndex()

	return slices.ContainsFunc(
		analyzer.runMembers(memberKey{name: anyName, kind: nextMember}),
		func(step memberFunction) bool {
			return step.inherits || step.declaration == nil || index.reachesLibrary(step)
		},
	) || slices.ContainsFunc(
		analyzer.runMembers(memberKey{name: anyName, kind: iteratorMember}),
		func(iterator memberFunction) bool {
			if iterator.declaration == nil {
				return true
			}

			disturbed := analyzer.disturbanceOfMember(iterator, iteratorMember)

			return !isGenerator(iterator.declaration) && disturbed.receiver.returned
		},
	)
}

func (analyzer *Analyzer) iteratesOutside(current *shimchecker.Type) bool {
	switch {
	case current == nil:
		return false
	case current.Flags()&shimchecker.TypeFlagsUnionOrIntersection != noFlags:
		return !slices.ContainsFunc(current.Types(), func(member *shimchecker.Type) bool {
			return !analyzer.iteratesOutside(member)
		})
	case current.Flags()&referenceFlags == noFlags:
		return true
	case current.Flags()&shimchecker.TypeFlagsObject == noFlags:
		return false
	default:
		return analyzer.isArrayLike(current) || analyzer.declaredOutside(current.Symbol()) &&
			slices.Contains(standardIterables(), current.Symbol().Name())
	}
}

// standardIterables are the types of the standard library whose iterator runs
// no code of the project. The iterator of any other type can be a generator of
// the project.
func standardIterables() []string {
	return append(typedArrays(),
		mapTypeName, setTypeName, readonlyMapTypeName, readonlySetTypeName, stringTypeName,
	)
}

func typedArrays() []string {
	return []string{
		"Int8Array", "Uint8Array", "Uint8ClampedArray", "Int16Array", "Uint16Array", "Int32Array", "Uint32Array",
		"Float16Array", "Float32Array", "Float64Array", "BigInt64Array", "BigUint64Array",
	}
}

// destructured handles a pattern that reads the value of holders: an array
// pattern iterates it, an object pattern can run a getter.
func (walker *ownershipWalker) destructured(pattern *shimast.Node, holders []*holder) {
	if walker.summary != nil && walker.analyzer.patternRuns(pattern) {
		walker.unanalysedCall()
	}

	walker.implicitlyHeld(pattern, holders, walker.analyzer.patternMembers(pattern),
		"what "+nodeText(walker.file, pattern)+" reads")
}

// patternRuns reports whether reading a value into a pattern can run code of
// the project.
func (analyzer *Analyzer) patternRuns(pattern *shimast.Node) bool {
	switch pattern.Kind {
	case shimast.KindArrayLiteralExpression:
		return analyzer.assignedPatternRuns(pattern)
	case shimast.KindObjectLiteralExpression:
		return analyzer.fieldsRun(pattern)
	case shimast.KindArrayBindingPattern:
		return analyzer.iterationRuns(pattern) || analyzer.nestedPatternRuns(pattern)
	case shimast.KindObjectBindingPattern:
		return analyzer.fieldsRun(pattern) || analyzer.nestedPatternRuns(pattern) ||
			slices.ContainsFunc(pattern.Elements(), func(element *shimast.Node) bool {
				return analyzer.nameConverts(element.PropertyName())
			})
	default:
		return false
	}
}

// assignedPatternRuns reports whether an array pattern of an assignment runs
// an iterator of the project that changes something. The type of the pattern is
// that of its targets: only the value assigned shows what is iterated, and the
// value of a pattern inside another one can be every iterator.
func (analyzer *Analyzer) assignedPatternRuns(pattern *shimast.Node) bool {
	value, written := writtenValue(pattern)
	if written && value != nil {
		return analyzer.iterationRuns(value)
	}

	disturbed := analyzer.disturbedByIterator([]*shimast.Node{pattern})

	return analyzer.memberIndex().generates || !disturbed.changesNothing()
}

// nameConverts reports whether a computed name, { [key]: value }, runs code of
// the project that changes something.
func (analyzer *Analyzer) nameConverts(name *shimast.Node) bool {
	return name != nil && name.Kind == shimast.KindComputedPropertyName && analyzer.conversionRuns(name.Expression())
}

func (analyzer *Analyzer) nestedPatternRuns(pattern *shimast.Node) bool {
	return slices.ContainsFunc(pattern.Elements(), func(element *shimast.Node) bool {
		return element.Name() != nil && analyzer.patternRuns(element.Name())
	})
}

// readFields handles a spread of a value into an object, which reads every
// field of the value.
func (walker *ownershipWalker) readFields(spread *shimast.Node) {
	value := spread.Expression()
	if walker.summary != nil && walker.analyzer.fieldsRun(value) {
		walker.unanalysedCall()
	}

	current := walker.analyzer.checker.GetTypeAtLocation(value)
	walker.implicitly(value, walker.analyzer.everyAccessor(current, getterMember), nodeText(walker.file, spread))
}

// fieldsRun reports whether reading the fields of a value can run a getter of
// the project that changes something. The type does not show every field, so
// every such getter counts, unless the value is an array.
func (analyzer *Analyzer) fieldsRun(value *shimast.Node) bool {
	return analyzer.libraryRuns([]*shimast.Node{value}, analyzer.unnamedMembers(value, getterMember))
}

// implicitRun applies what evaluating an expression runs without a call: a
// getter, the conversion of an object to a number or a string, or the
// iterator of an object. That code can change what other references see, like
// a call.
func (prover *prover) implicitRun(node *shimast.Node) {
	if !prover.analyzer.ownership {
		return
	}

	effects, runs := prover.analyzer.implicitEffects(node)
	if !runs {
		return
	}

	prover.obligateBorrowedDuring(node, nodeText(prover.file, node), effects)
	prover.nextEpoch()
}

// implicitEffects is what evaluating an expression runs without a call, nil
// when that is not known, and false when it runs nothing that changes a
// value.
func (analyzer *Analyzer) implicitEffects(node *shimast.Node) (*functionEffects, bool) {
	switch node.Kind {
	case shimast.KindElementAccessExpression:
		if analyzer.conversionRuns(node.AsElementAccessExpression().ArgumentExpression) {
			return nil, true
		}

		return analyzer.getterEffects(node)
	case shimast.KindPropertyAccessExpression:
		return analyzer.getterEffects(node)
	case shimast.KindIdentifier:
		disturbed := analyzer.disturbedByGlobal(node)

		return nil, !disturbed.changesNothing()
	case shimast.KindBinaryExpression:
		return nil, analyzer.operatorRuns(node.AsBinaryExpression())
	case shimast.KindPostfixUnaryExpression:
		return nil, analyzer.conversionRuns(node.AsPostfixUnaryExpression().Operand)
	case shimast.KindPrefixUnaryExpression:
		unary := node.AsPrefixUnaryExpression()

		return nil, unary.Operator != shimast.KindExclamationToken && analyzer.conversionRuns(unary.Operand)
	default:
		return nil, analyzer.partsSpread(node)
	}
}

// partsSpread reports whether a part that an array, an object or a call
// spreads runs code of the project that changes something.
func (analyzer *Analyzer) partsSpread(node *shimast.Node) bool {
	switch node.Kind {
	case shimast.KindArrayLiteralExpression:
		return slices.ContainsFunc(node.Elements(), analyzer.spreadRuns)
	case shimast.KindCallExpression, shimast.KindNewExpression:
		return slices.ContainsFunc(node.Arguments(), analyzer.spreadRuns)
	case shimast.KindObjectLiteralExpression:
		return slices.ContainsFunc(node.Properties(), analyzer.spreadFieldsRun)
	default:
		return false
	}
}

// operatorRuns reports whether an operator runs code of the project that changes
// something: in converts its left side to a name, instanceof asks the right side.
func (analyzer *Analyzer) operatorRuns(expression *shimast.BinaryExpression) bool {
	switch expression.OperatorToken.Kind {
	case shimast.KindInKeyword:
		return analyzer.conversionRuns(expression.Left) ||
			analyzer.libraryRuns([]*shimast.Node{expression.Right}, proxyMember)
	case shimast.KindInstanceOfKeyword:
		return analyzer.libraryRuns([]*shimast.Node{expression.Left, expression.Right}, instanceMember)
	default:
		return analyzer.convertsOperands(expression) && analyzer.conversionRuns(expression.Left, expression.Right)
	}
}

func (analyzer *Analyzer) spreadRuns(element *shimast.Node) bool {
	return element.Kind == shimast.KindSpreadElement && analyzer.iterationRuns(element.Expression())
}

func (analyzer *Analyzer) spreadFieldsRun(property *shimast.Node) bool {
	return property.Kind == shimast.KindSpreadAssignment && analyzer.fieldsRun(property.Expression()) ||
		property.Name() != nil && analyzer.nameConverts(property.Name())
}

// getterEffects is what reading a member runs, and false when no getter of
// the project that changes something can be behind it.
func (analyzer *Analyzer) getterEffects(node *shimast.Node) (*functionEffects, bool) {
	name, known := analyzer.accessedName(node)
	if !known {
		return nil, analyzer.libraryRuns(
			[]*shimast.Node{node.Expression()}, analyzer.membersBehind(node, getterMember))
	}

	effects := analyzer.accessorEffects(node, name, getterMember)

	return effects, effects != nil && !effects.disturbed.changesNothing()
}

// disposedNames are the names of a using declaration whose disposal does more
// with the value than reading it.
func (walker *ownershipWalker) disposedNames(list *shimast.Node) []*shimast.Node {
	if list.Kind != shimast.KindVariableDeclarationList || list.Flags&shimast.NodeFlagsUsing == noFlags {
		return nil
	}

	var names []*shimast.Node

	for _, declaration := range list.AsVariableDeclarationList().Declarations.Nodes {
		effect := walker.analyzer.implicitEffect(walker.analyzer.disposingFunctions(declaration.Name()))
		if effect.escaped != nil || effect.changed || effect.thrown {
			names = append(names, declaration.Name())
		}
	}

	return names
}

// disposal is the code that a using declaration runs at the end of its block
// when it does more with the value than reading it, or nil.
func (walker *ownershipWalker) disposal(statement *shimast.Node) *lastCode {
	list := statement
	if statement.Kind == shimast.KindVariableStatement {
		list = statement.AsVariableStatement().DeclarationList
	}

	names := walker.disposedNames(list)
	if len(names) == settings.EmptyLength && !isAwaitUsing(list) {
		return nil
	}

	return &lastCode{place: list, how: "the end of its block", walk: func() bool {
		if isAwaitUsing(list) {
			walker.awaits(list)
		}

		for _, name := range names {
			walker.implicitly(name, walker.analyzer.disposingFunctions(name),
				"the end of the block of "+nodeText(walker.file, name))
		}

		return false
	}}
}

// blockOfUsing is the block or the loop at whose end a using declaration runs
// Symbol.dispose.
func blockOfUsing(list *shimast.Node) *shimast.Node {
	if list.Parent.Kind == shimast.KindVariableStatement {
		return list.Parent.Parent
	}

	return list.Parent
}

// dispose applies what the using declarations of a block run at its end,
// however the block ends.
func (prover *prover) dispose(statements []*shimast.Node) {
	for _, statement := range slices.Backward(statements) {
		if statement.Kind == shimast.KindVariableStatement {
			prover.disposeList(statement.AsVariableStatement().DeclarationList)
		}
	}
}

func (prover *prover) disposeList(list *shimast.Node) {
	if list.Flags&shimast.NodeFlagsUsing == noFlags {
		return
	}

	if isAwaitUsing(list) {
		prover.obligateBorrowedAt(list, diagnostic.WhenItAwaits)
	}

	for _, declaration := range slices.Backward(list.AsVariableDeclarationList().Declarations.Nodes) {
		prover.obligateBorrowedDuring(declaration, "the end of the block of "+
			nodeText(prover.file, declaration.Name()), nil)
	}

	prover.nextEpoch()
}

// yieldExpression walks yield value: the code that runs through the generator
// gets the value, like a returned one.
func (walker *ownershipWalker) yieldExpression(node *shimast.Node) {
	yielded := node.AsYieldExpression().Expression
	if yielded == nil {
		return
	}

	walker.expression(yielded)
	walker.returned(yielded)
}
