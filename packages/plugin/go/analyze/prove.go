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
	assigned           map[string]bool
	changes            map[int]*epochChange
	file               *shimast.SourceFile
	given              *givenArguments
	scope              *shimast.Node
	inferredField      *shimast.Node
	groups             *groupReader
	spreads            map[*shimast.Node]value
	attempts           map[attempt]*prover
	exposing           map[exposedSource]bool
	exposedObjects     map[exposedObject]bool
	exposedAround      map[*identity]bool
	returnShape        *shape
	analyzer           *Analyzer
	unstable           map[string]bool
	volatile           map[string]bool
	escaping           map[string]bool
	outerConstants     map[*shimast.Symbol]value
	bigIntegers        map[*shimast.Symbol]string
	madeNames          map[*shimast.Symbol]bool
	localNames         map[holderName]bool
	undecidedSnapshots map[undecidedSnapshot]*arraySnapshot
	outside            *sharedMap[*shimast.Symbol, value]
	declared           map[*shimast.Symbol]*shape
	state              *sharedMap[*shimast.Symbol, value]
	statements         map[shimast.Kind]func(statement *shimast.Node) bool
	objectTypes        map[*shimast.Node]*shape
	code               *provenCode
	readConstants      map[*shimast.Symbol]bool
	variables          *assignedVariables
	obligating         map[obligatedObject]bool
	lending            map[*identity]bool
	lendingSources     map[*shimast.Node]bool
	arbitraryIndex     *elementIndex
	seenThrowing       map[*shimast.Node]bool
	meetings           map[string][][]smt.Term
	promise            *promisedPredicate
	chosenErrors       map[*shimast.Node]smt.Term
	errorNames         map[*shimast.Symbol]smt.Term
	truths             map[*shimast.Symbol]smt.Term
	definitions        map[int]bool
	expressions        map[shimast.Kind]func(node *shimast.Node) value
	results            map[string]value
	targets            map[*shimast.Node]value
	name               string
	leaving            []leftPath
	path               []smt.Term
	obligations        []obligation
	declarations       []smt.Declaration
	loops              []*loop
	awaited            []awaitedConditions
	hypotheses         []smt.Term
	hypothesisText     []string
	observe            []smt.Observed
	borrowed           []borrowedValue
	followed           []*followedName
	guarded            []guardedValue
	runs               []*unrolledRun
	exposures          []exposure
	opaque             []opaqueValue
	lengths            []*textLength
	cut                [][]smt.Term
	exposedSources     []exposedSource
	resolving          []*shimast.Node
	chainStops         []chainStop
	present            int
	marks              int
	carryingLoops      int
	unrolledPosition   int
	loosenings         int
	resumed            int
	newestEpoch        int
	fresh              int
	epoch              int
	identities         int
	unrolling          int
	iterations         int
	guarding           int
	unanswered         int
	cutKnown           bool
	cutPossible        bool
	past               bool
	disturbed          bool
	hasSeveralLoops    bool
	strong             bool
	exactly            bool
	exposingUnanalysed bool
	passingToLibrary   bool
	resolves           bool
}

// newProver makes the prover of a scope, which runs code, whose nodes can be nil.
func (analyzer *Analyzer) newProver(
	file *shimast.SourceFile, name string, scope *shimast.Node, code ...*shimast.Node,
) *prover {
	names := analyzer.scanScope(code)
	prover := &prover{
		analyzer:       analyzer,
		file:           file,
		scope:          scope,
		spreads:        map[*shimast.Node]value{},
		name:           name,
		state:          newSharedMap[*shimast.Symbol, value](),
		declared:       map[*shimast.Symbol]*shape{},
		outerConstants: map[*shimast.Symbol]value{}, outside: newSharedMap[*shimast.Symbol, value](),
		volatile:    names.volatile,
		unstable:    names.unstable,
		escaping:    names.escaping,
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
		exposures:  nil,
		chainStops: nil,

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
			target:    target("initial value of field "+name, "", storesText+name, equalsText),
			path:      "",
			condition: nil,
			optional:  property.QuestionToken() != nil,
			written:   false,
		})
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
