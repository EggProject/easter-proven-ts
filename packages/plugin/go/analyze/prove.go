package analyze

import (
	"strconv"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// opaqueValue is a value the prover does not analyse: the result of a call
// without a contract, a property read, a variable assigned in a loop. A
// disproof that depends on one is CP200, not CP100.
type opaqueValue struct {
	// witness is a condition under which the constant is the value JavaScript
	// gives, or nil when none is known: a counterexample that satisfies the
	// witness of every such value it depends on is real.
	witness *smt.Term
	name    string
	what    string
}

// prover symbolically executes one function body (or the top level of a
// module) and collects its obligations. Unknown constructs become opaque
// values of their TypeScript type, so every obligation is still checked.
type prover struct {
	// assigned are the names of the variables the scope assigns anywhere.
	assigned map[string]bool
	// changes are the epochs that differ from an earlier one only in what is noted there.
	changes map[int]*epochChange
	file    *shimast.SourceFile
	// given is the call whose callee gets its arguments, or nil.
	given *givenArguments
	// scope is the function being proven, or the top level of the file.
	scope *shimast.Node
	// inferredField is the field without an annotation whose initial value is proven, or nil.
	inferredField *shimast.Node
	// groups are the values of the scope that can share an object; nil until a
	// call asks for them.
	groups *groupReader
	// spreads are the values of the spread arguments evaluated so far.
	spreads map[*shimast.Node]value
	// nested are the names that a nested function mentions: it reads them by their type.
	nested map[string][]*shimast.Node
	// partReads are the parts that an index signature gives, as they were read (readAgain).
	partReads map[partKey]value
	// keptParts are the epochs that took no part away (keepsParts).
	keptParts map[int]keptParts
	// attempts are the runs of the same code with other loops, by how they were run (attempt).
	attempts map[attempt]*prover
	// exposing are the unknown values that the exposure at work has met, or nil
	// between two of them: what a value holds can lead back to it.
	exposing map[exposedSource]bool
	// exposedObjects are the objects that the exposure at work has met, or nil.
	exposedObjects map[exposedObject]bool
	// exposedAround are the objects whose containers the exposure at work has
	// exposed, or nil between two of them: two objects can hold each other.
	exposedAround  map[*identity]bool
	returnShape    *shape
	analyzer       *Analyzer
	unstable       map[string]bool
	volatile       map[string]bool
	escaping       map[string]bool
	outerConstants map[*shimast.Symbol]value
	// bigIntegers are the parameters of the type bigint that nothing assigns.
	bigIntegers map[*shimast.Symbol]string
	// madeNames remembers which names are those of objects that only they name (madeHere).
	madeNames map[*shimast.Symbol]bool
	// localNames remembers which variables only their own function names (isLocalName).
	localNames map[holderName]bool
	// undecidedSnapshots are what stands for the arrays that undecidedArray was asked about.
	undecidedSnapshots map[undecidedSnapshot]*arraySnapshot
	// outside is what the function knows about variables that it does not declare.
	outside    *sharedMap[*shimast.Symbol, value]
	declared   map[*shimast.Symbol]*shape
	state      *sharedMap[*shimast.Symbol, value]
	statements map[shimast.Kind]func(statement *shimast.Node) bool
	// objectTypes are the declared types of the objects whose fields are accessed.
	objectTypes map[*shimast.Node]*shape
	// code is what this prover runs, so that it can be run again.
	code *provenCode
	// readConstants are the constants whose values mayHoldConditions is reading.
	readConstants map[*shimast.Symbol]bool
	// variables are the types of the variables that get more than one value.
	variables *assignedVariables
	// obligating holds the objects whose obligations are being recorded, so that
	// a recursive type and an object that holds itself end (addsNoObligation).
	obligating map[obligatedObject]bool
	// lending holds the arguments of the call being evaluated whose facts the
	// callee's parameter types give after the call: passing them does not
	// expose them.
	lending map[*identity]bool
	// lendingSources are the arguments of that call that are not known and that it
	// leaves as they are.
	lendingSources map[*shimast.Node]bool
	// arbitraryIndex is the index that stands for any place of a list that a loop carries, or nil (anyIndex).
	arbitraryIndex *elementIndex
	// seenThrowing are the expressions after which an exception was noted.
	seenThrowing map[*shimast.Node]bool
	// meetings are the ways that meet under a name, which stands for one of them in a path (nameEnd).
	meetings map[string][][]smt.Term
	// promise is what the type predicate of the function promises, or nil.
	promise      *promisedPredicate
	chosenErrors map[*shimast.Node]smt.Term
	// errorNames are whether the names that have one value are an Error, and chosenErrors whether
	// the values that a condition chose are one.
	errorNames map[*shimast.Symbol]smt.Term
	// truths are whether the parameters that nothing assigns count as true (unknownTruthiness).
	truths map[*shimast.Symbol]smt.Term
	// definitions are the positions of the hypotheses that cost z3 many steps
	// (textLength).
	definitions map[int]bool
	expressions map[shimast.Kind]func(node *shimast.Node) value
	// results are the results of operations read so far, by operation and
	// operands: the same operation on the same operands has one result.
	results map[string]value
	// targets are the values of the object and the key of the members that are
	// being assigned (evaluateTarget).
	targets map[*shimast.Node]value
	name    string
	// leaving are the paths that left the statements around them and did not end anywhere yet.
	leaving      []leftPath
	path         []smt.Term
	obligations  []obligation
	declarations []smt.Declaration
	// loops are the loops executed so far, in order.
	loops []*loop
	// awaited are the results of calls whose conditions nobody has asked for yet.
	awaited        []awaitedConditions
	hypotheses     []smt.Term
	hypothesisText []string
	observe        []smt.Observed
	// borrowed are the parameters of the function and the constants of a module
	// it uses, which must have their declared types wherever other code runs.
	borrowed []borrowedValue
	// followed are the names whose values are not known.
	followed []*followedName
	// guarded are the values read from a text that can be undefined, in order.
	guarded []guardedValue
	// runs are the times that a loop was run iteration by iteration.
	runs []*unrolledRun
	// exposures are the objects in the order they were exposed in, with what
	// was so before.
	exposures []exposure
	opaque    []opaqueValue
	// lengths are the lengths of texts read so far, in order.
	lengths []*textLength
	// cut are the paths on which a loop needs more iterations than were written out.
	cut [][]smt.Term
	// exposedSources are the unknown values stored so far, for sourceExposed.
	exposedSources []exposedSource
	// resolving are the expressions whose type objectType is working out.
	resolving []*shimast.Node
	// chainStops are the ?. at which the optional chain being evaluated can stop.
	chainStops []chainStop
	// present is the current epoch while past is set (see inPresent).
	present int
	// marks counts the labels that show in a model which path was taken.
	marks int
	// carryingLoops is the number of loops around the current place that need an invariant.
	carryingLoops int
	// unrolledPosition is the iteration bounded unrolling executes, or
	// notUnrolling.
	unrolledPosition int
	// loosenings counts the walks of loosen.
	loosenings int
	// resumed is the epoch in which the code that runs through a generator
	// last ran.
	resumed int
	// newestEpoch is the last epoch that started. No two epochs share a number,
	// also when an earlier one is current again (see at).
	newestEpoch int
	fresh       int
	// epoch counts the calls and writes so far: a mutable field or array read
	// in an earlier epoch could have changed since.
	epoch int
	// identities counts the objects, so that each has a number.
	identities int
	// unrolling is the number of iterations of each loop that are written out, or 0.
	unrolling int
	// iterations counts the iterations written out so far, of all loops.
	iterations int
	// guarding is the number of try statements around the current place.
	guarding int
	// unanswered counts the questions about candidates for an invariant that had no answer.
	unanswered int
	// cutKnown is set when cutPossible was worked out.
	cutKnown bool
	// cutPossible is whether a run can need more iterations than were written out.
	cutPossible bool
	// past is set while epoch is an earlier one: what is read then is kept beside
	// what is known now.
	past bool
	// disturbed is set when a call or a loop can have changed an object.
	disturbed bool
	// hasSeveralLoops is set when a counterexample has to name the loop of an iteration.
	hasSeveralLoops bool
	// strong is set while more invariants are looked for than usual.
	strong bool
	// exactly is set when no loop ends before its written iterations, unless its code says so.
	exactly bool
	// exposingUnanalysed is set while values are exposed to code the prover
	// does not analyse.
	exposingUnanalysed bool
	// passingToLibrary is set while a function of the library gets its arguments.
	passingToLibrary bool
	// resolves marks a function whose declared return type is Promise<Type>:
	// returnShape is Type, and a returned expression is proven by the value
	// it resolves to.
	resolves bool
}

// newProver makes the prover of a scope, which runs code, whose nodes can be nil.
func (analyzer *Analyzer) newProver(
	file *shimast.SourceFile, name string, scope *shimast.Node, code ...*shimast.Node,
) *prover {
	names := analyzer.scanScope(code)
	prover := &prover{
		analyzer: analyzer,
		file:     file,
		scope:    scope,
		spreads:  map[*shimast.Node]value{},
		name:     name,
		state:    newSharedMap[*shimast.Symbol, value](),
		declared: map[*shimast.Symbol]*shape{}, partReads: map[partKey]value{}, keptParts: map[int]keptParts{},
		outerConstants: map[*shimast.Symbol]value{}, outside: newSharedMap[*shimast.Symbol, value](),
		volatile:    names.volatile,
		unstable:    names.unstable,
		escaping:    names.escaping,
		nested:      names.nested,
		targets:     map[*shimast.Node]value{},
		returnShape: anythingShape(), resolves: false,
		declarations: nil, obligations: nil, opaque: nil, observe: nil,
		hypothesisText: nil, hypotheses: nil,
		definitions: map[int]bool{},
		guarded:     nil,
		lengths:     nil, results: map[string]value{},
		assigned:    namesAssignedAnywhere(code),
		bigIntegers: map[*shimast.Symbol]string{}, given: nil,
		path:  nil,
		fresh: noVariables, arbitraryIndex: nil, identities: notNumbered,
		epoch: firstEpoch, newestEpoch: firstEpoch,
		changes: map[int]*epochChange{}, madeNames: map[*shimast.Symbol]bool{},
		localNames:  map[holderName]bool{},
		past:        false,
		present:     firstEpoch,
		obligating:  map[obligatedObject]bool{},
		expressions: nil,
		statements:  nil,
		loops:       nil, promise: nil, truths: map[*shimast.Symbol]smt.Term{},
		errorNames: map[*shimast.Symbol]smt.Term{}, chosenErrors: map[*shimast.Node]smt.Term{},
		borrowed: nil, followed: nil,
		lending: nil, lendingSources: nil,
		exposures: nil, chainStops: nil,

		passingToLibrary: false, exposedAround: nil, exposedSources: nil, exposing: nil, exposedObjects: nil,
		exposingUnanalysed: false, disturbed: false, resumed: firstEpoch, loosenings: notLoosened,
		inferredField: nil, groups: nil, awaited: nil, carryingLoops: settings.EmptyLength,

		objectTypes: map[*shimast.Node]*shape{}, resolving: nil, readConstants: map[*shimast.Symbol]bool{},
		variables: newAssignedVariables(), undecidedSnapshots: map[undecidedSnapshot]*arraySnapshot{},

		leaving: nil, meetings: map[string][][]smt.Term{}, seenThrowing: map[*shimast.Node]bool{},
		guarding: settings.EmptyLength,

		code: nil, attempts: map[attempt]*prover{}, unrolling: settings.EmptyLength, iterations: settings.EmptyLength,
		cut: nil, cutKnown: false, cutPossible: false, runs: nil, marks: settings.EmptyLength,
		hasSeveralLoops: false, strong: false, exactly: false, unrolledPosition: notUnrolling,
		unanswered: settings.EmptyLength,
	}
	prover.expressions = prover.expressionEvaluators()
	prover.statements = prover.statementExecutors()

	return prover
}

// freshVariable declares a new constant. Its name is variable0, variable1 and
// so on in the order the symbolic execution creates constants, never derived
// from the source: z3 can answer differently for the same formula under
// other symbol names, so a renamed identifier must give the same query.
// Messages name values through the source names kept beside the terms
// (Observed labels, opaque descriptions and hypothesis texts).
func (prover *prover) freshVariable(sort smt.Sort) smt.Term {
	name := settings.ConstantNamePrefix + strconv.Itoa(prover.fresh)
	prover.fresh++
	prover.declarations = append(prover.declarations, smt.Declaration{Name: name, Sort: sort})

	return smt.Variable(name, sort)
}

// opaqueOf returns an unanalysed value of the TypeScript type of node.
func (prover *prover) opaqueOf(node *shimast.Node, what string) value {
	sort, found := prover.analyzer.sortOfType(node)
	if !found {
		return unknownValue()
	}

	return prover.opaqueValue(sort, what)
}

func (prover *prover) opaqueValue(sort smt.Sort, what string) value {
	term := prover.freshVariable(sort)
	prover.unanalysed(term, what)

	return scalarValue(term)
}

// sortOfType maps the TypeScript type of an expression to an SMT sort. An
// obligation reads parts of a value without a node: their sort is not known.
func (analyzer *Analyzer) sortOfType(node *shimast.Node) (smt.Sort, bool) {
	if node == nil {
		return smt.Float, false
	}

	typeAtNode := analyzer.checker.GetTypeAtLocation(node)
	if typeAtNode == nil {
		return smt.Float, false
	}

	return sortOf(typeAtNode)
}

// sortOf maps a TypeScript type to an SMT sort.
func sortOf(current *shimchecker.Type) (smt.Sort, bool) {
	flags := current.Flags()
	switch {
	case flags&shimchecker.TypeFlagsNumberLike != noFlags:
		return smt.Float, true
	case flags&shimchecker.TypeFlagsStringLike != noFlags:
		return smt.String, true
	case flags&shimchecker.TypeFlagsBooleanLike != noFlags:
		return smt.Boolean, true
	default:
		return smt.Float, false
	}
}

func sortOfPrimitive(primitive string) smt.Sort {
	switch primitive {
	case settings.StringName:
		return smt.String
	case primitiveBoolean:
		return smt.Boolean
	}

	return smt.Float
}

// proveFunction checks every obligation in the body of a function: its
// returns against its declared return type (the values they resolve to for
// Promise<Type>), the arguments it passes to
// parameters, and the values it stores in variables, fields and elements.
// The callback of an inlined forEach is proven as the body of a loop of the
// function that calls forEach.
func (analyzer *Analyzer) proveFunction(file *shimast.SourceFile, function *shimast.Node, returns returnTypeContracts) {
	if analyzer.isInlinedForEachCallback(function) {
		return
	}

	code := append(parameterCode(function), function.Body())

	analyzer.prove(provenCode{
		prover: func() *prover { return analyzer.newProver(file, functionName(function), function, code...) },
		run:    func(prover *prover) { prover.runFunction(function, returns, code) },
	})
}

// runFunction runs the code of a function.
func (prover *prover) runFunction(function *shimast.Node, returns returnTypeContracts, code []*shimast.Node) {
	prover.returnShape, prover.resolves = returns.shape, returns.resolves
	prover.promise = prover.analyzer.promiseOf(function)
	// The default value of a parameter can give this to a weaker type.
	prover.followFields(code)

	for _, parameter := range function.Parameters() {
		prover.bindParameter(parameter)
		prover.followParameter(parameter)
	}

	prover.believeCallbackKey(function)

	body := function.Body()
	if body.Kind != shimast.KindBlock {
		prover.returnValue(body)
		prover.obligateBorrowedAtExit(body)
	} else if statements := body.AsBlock().Statements.Nodes; !prover.executeStatements(statements) {
		end := body
		if count := len(statements); count > settings.EmptyLength {
			end = statements[count-singleArgument]
		}

		prover.obligatePromiseAtEnd(function, end)
		prover.obligateBorrowedAtExit(end)
	}
}

// proveStatements checks the obligations of code that is not a function body:
// the top level of a module and class static blocks.
func (analyzer *Analyzer) proveStatements(
	file *shimast.SourceFile,
	name string,
	scope *shimast.Node,
	statements []*shimast.Node,
) {
	analyzer.prove(provenCode{
		prover: func() *prover { return analyzer.newProver(file, name, scope, scope) },
		run: func(prover *prover) {
			if !prover.executeStatements(statements) && len(statements) > settings.EmptyLength {
				prover.obligateBorrowedAtExit(statements[len(statements)-singleArgument])
			}
		},
	})
}

// proveInitializer checks the obligations of a class field initializer.
func (analyzer *Analyzer) proveInitializer(file *shimast.SourceFile, property *shimast.Node) {
	name := "field " + nodeText(file, property.Name())

	analyzer.prove(provenCode{
		prover: func() *prover {
			return analyzer.newProver(file, name, property.Initializer(), property.Initializer())
		},
		run: func(prover *prover) { prover.runInitializer(property) },
	})
}

// runInitializer runs the initializer of a class field.
func (prover *prover) runInitializer(property *shimast.Node) {
	if property.Type() == nil && !isStatic(property) {
		prover.inferredField = property
	}

	initial := prover.value(property.Initializer())
	if property.Type() != nil {
		name := nodeText(prover.file, property.Name())
		prover.obligateShape(prover.analyzer.shapeOf(property.Type()), initial, place{
			node:      property.Initializer(),
			target:    target(initialOfField+name, "", storesText+name, equalsText),
			path:      "",
			condition: nil,
			optional:  property.QuestionToken() != nil,
			written:   false,
		})
	}

	if property.Type() == nil {
		prover.obligateInferred(property.Name(), property.Initializer(), initialOfField, initial)
		prover.obligatePresentParts(prover.analyzer.checker.GetTypeAtLocation(property.Name()), initial,
			prover.inferredPlace(property.Name(), property.Initializer(), initialOfField),
			map[presentPart]bool{})
	}

	prover.obligateBorrowedAtExit(property.Initializer())
}

func (prover *prover) bindParameter(parameter *shimast.Node) {
	name := parameter.Name()

	switch {
	case name == nil || parameter.Type() == nil:
		prover.standsIn(parameter.Initializer())
		prover.runPattern(name, func(standard *shimast.Node) { prover.standsIn(standard) })
	case isPattern(name):
		prover.bindParameterPattern(parameter)
	case name.Kind == shimast.KindIdentifier:
		prover.bindNamedParameter(parameter, name)
	default:
	}
}

func (prover *prover) bindNamedParameter(parameter, name *shimast.Node) {
	declaration := parameter.AsParameterDeclaration()
	symbol := prover.symbolOf(name)
	prover.bindBigInteger(declaration, symbol, name.Text())

	declared := prover.analyzer.shapeOf(declaration.Type)
	if symbol == nil || prover.analyzer.showsNothing(declared) ||
		declared.kind == shapeScalar && declared.contract.DefinitionError != nil {
		prover.standsIn(declaration.Initializer)

		return
	}

	received := prover.analyzer.receivedShape(parameter)
	prover.obligateDefault(declaration.Initializer, received, "parameter "+name.Text())

	if declaration.QuestionToken != nil {
		return
	}

	prover.declared[symbol] = declared
	given := prover.assumeFresh(received, name.Text(), name)
	prover.state.set(symbol, given)

	if given.array != nil {
		given.array.identity.received = true
	}

	prover.escape(name.Text(), prover.state.at(symbol))
	prover.observeValue(name.Text(), prover.state.at(symbol))
	prover.recordBorrowed("parameter "+name.Text(), declared, prover.state.at(symbol))
}

// runPattern evaluates the computed keys and the default values in the pattern of a
// parameter, which run at every call: standsIn is what happens to a default value. The
// names keep the values nobody knows.
func (prover *prover) runPattern(pattern *shimast.Node, standsIn func(standard *shimast.Node)) {
	if pattern == nil {
		return
	}

	pattern.ForEachChild(func(element *shimast.Node) bool {
		if element.Kind == shimast.KindBindingElement {
			binding := element.AsBindingElement()
			prover.implicitName(binding.PropertyName)
			standsIn(binding.Initializer)
			prover.runPattern(element.Name(), standsIn)
		}

		return false
	})
}

// recordBorrowed records a parameter whose value is an object or an array:
// with ownership it must have its declared type where the function returns.
func (prover *prover) recordBorrowed(name string, declared *shape, bound value) {
	if prover.analyzer.ownership && (bound.object != nil || bound.array != nil) {
		prover.borrowed = append(prover.borrowed, borrowedValue{declared: declared, name: name, value: bound})
	}
}

// obligateDefault records the obligations of the default value of a parameter,
// or of a name in a pattern, and returns this value. What it asserts holds only where it runs.
func (prover *prover) obligateDefault(fallback *shimast.Node, declared *shape, name string) value {
	if fallback == nil {
		return unknownValue()
	}

	path := prover.path
	standard := prover.value(fallback)
	prover.obligateShape(declared, standard, place{
		node:      fallback,
		target:    target("default value of "+name, "", "defaults to", ""),
		path:      "",
		condition: nil,
		optional:  false,
		written:   false,
	})
	prover.path = path
	prover.havoc(fallback, defaultLeftOut)

	return standard
}

func (prover *prover) symbolOf(identifier *shimast.Node) *shimast.Symbol {
	return prover.analyzer.checker.GetSymbolAtLocation(identifier)
}

// returnValue records the obligations of a returned expression, and gives the position of the
// first one about the value itself: those before it are about what the expression runs.
func (prover *prover) returnValue(expression *shimast.Node) int {
	returned, first := prover.returned(expression), len(prover.obligations)
	prover.obligateShape(prover.returnShape, returned, place{
		node:      expression,
		target:    target("return value", "", "returns", ""),
		path:      "",
		condition: nil,
		optional:  false,
		written:   false,
	})
	prover.obligatePromise(expression, returned)

	return first
}

// returned is the value a returned expression gives the caller: the value it
// resolves to in a function that declares Promise<Type>.
func (prover *prover) returned(expression *shimast.Node) value {
	if prover.resolves {
		return prover.settled(expression, nil)
	}

	return prover.value(expression)
}
