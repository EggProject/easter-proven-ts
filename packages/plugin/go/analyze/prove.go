package analyze

import (
	"fmt"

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
	expressions    map[shimast.Kind]func(node *shimast.Node) value
	file           *shimast.SourceFile
	returnShape    *shape
	analyzer       *Analyzer
	unstable       map[string]bool
	volatile       map[string]bool
	escaping       map[string]bool
	outerConstants map[*shimast.Symbol]value
	declared       map[*shimast.Symbol]*shape
	state          map[*shimast.Symbol]value
	statements     map[shimast.Kind]func(statement *shimast.Node) bool
	// obligating holds the object shapes whose obligations are being recorded,
	// so that a recursive type ends.
	obligating map[*shape]bool
	// lending holds the arguments of the call being evaluated whose facts the
	// callee's parameter types give after the call: passing them does not
	// expose them.
	lending map[*identity]bool
	// definitions are the positions of the hypotheses that cost z3 many steps
	// (textLength).
	definitions map[int]bool
	// results are the results of operations read so far, by operation and
	// operands: the same operation on the same operands has one result.
	results map[string]value
	// assigned are the names of the variables the scope assigns anywhere.
	assigned map[string]bool
	// bigIntegers are the parameters of the type bigint that nothing assigns.
	bigIntegers map[*shimast.Symbol]string
	// judged are the loops of the scope whose end is decided.
	judged map[*shimast.Node]bool
	// iterated are the values whose elements the loops take.
	iterated map[*shimast.Node]value
	// code is the function that is executed, or the class for its constructor.
	code           *shimast.Node
	name           string
	opaque         []opaqueValue
	observe        []smt.Observed
	hypothesisText []string
	hypotheses     []smt.Term
	// guarded are the values read from a text that can be undefined, in order.
	guarded []guardedValue
	// lengths are the lengths of texts read so far, in order.
	lengths      []*textLength
	path         []smt.Term
	obligations  []obligation
	declarations []smt.Declaration
	// loops are the loops executed so far, in order.
	loops []*loop
	// borrowed are the parameters the function borrows, which must have their
	// declared types where it returns.
	borrowed []borrowedParameter
	// chainStops are the conditions under which the optional chain being
	// evaluated stops at one of its ?.
	chainStops []smt.Term
	// scope is the code that is proven.
	scope []*shimast.Node
	// rounds are the rounds that are being run, the innermost at the end.
	rounds []*loopRound
	// reads are the values of the fields, elements and calls read so far.
	reads []readValue
	fresh int
	// epoch counts the calls and writes so far: a mutable field or array read
	// in an earlier epoch could have changed since.
	epoch int
	// newestEpoch is the last epoch that started. No two epochs share a number,
	// also when an earlier one is current again (see at).
	newestEpoch int
	// unrolledPosition is the iteration bounded unrolling executes, or
	// notUnrolling.
	unrolledPosition int
	// inputs is the number of constants of the parameters.
	inputs int
	// past is set while epoch is an earlier one: what is read then is kept beside
	// what is known now.
	past bool
	// readByIndex is set when an element is read at an index that is not a
	// literal.
	readByIndex bool
	// exposingUnanalysed is set while values are exposed to code the prover
	// does not analyse.
	exposingUnanalysed bool
	// unjudged says that the loops that run now are judged by another run.
	unjudged bool
	// resolves marks a function whose declared return type is Promise<Type>:
	// returnShape is Type, and a returned expression is proven by the value
	// it resolves to.
	resolves bool
}

// newProver makes the prover of the code in scope, whose nodes can be nil.
func (analyzer *Analyzer) newProver(file *shimast.SourceFile, name string, scope ...*shimast.Node) *prover {
	names := scanScope(scope, analyzer.isInlinedForEachCallback)
	prover := &prover{
		analyzer:       analyzer,
		file:           file,
		name:           name,
		state:          map[*shimast.Symbol]value{},
		declared:       map[*shimast.Symbol]*shape{},
		outerConstants: map[*shimast.Symbol]value{},
		volatile:       names.volatile,
		unstable:       names.unstable,
		escaping:       names.escaping,
		returnShape:    anythingShape(),
		resolves:       false,
		declarations:   nil,
		obligations:    nil,
		opaque:         nil,
		observe:        nil,
		hypothesisText: nil,
		hypotheses:     nil,
		definitions:    map[int]bool{},
		guarded:        nil,
		lengths:        nil,
		results:        map[string]value{},
		assigned:       namesAssignedAnywhere(scope),
		bigIntegers:    map[*shimast.Symbol]string{},
		path:           nil,
		fresh:          noVariables,
		epoch:          firstEpoch,
		newestEpoch:    firstEpoch,
		past:           false,
		obligating:     map[*shape]bool{},
		expressions:    nil,
		statements:     nil,
		loops:          nil,
		borrowed:       nil,
		lending:        nil,
		readByIndex:    false,
		chainStops:     nil,

		exposingUnanalysed: false,

		unrolledPosition: notUnrolling,

		scope: scope, judged: map[*shimast.Node]bool{}, iterated: map[*shimast.Node]value{},
		rounds: nil, reads: nil, inputs: noVariables, unjudged: false,
		code: nil,
	}
	prover.expressions = prover.recordingReads(prover.expressionEvaluators())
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
	name := fmt.Sprintf("variable%d", prover.fresh)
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
	prover.opaque = append(prover.opaque, opaqueValue{name: term.Text, what: what, witness: nil})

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

	flags := typeAtNode.Flags()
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

	prover := analyzer.newProver(file, functionName(function), append(parameterCode(function), function.Body())...)

	prover.returnShape, prover.resolves = returns.shape, returns.resolves
	for _, parameter := range function.Parameters() {
		prover.bindParameter(parameter)
	}

	prover.inputs = len(prover.declarations)
	prover.startCode(function)

	body := function.Body()
	if body.Kind != shimast.KindBlock {
		prover.returnValue(body)
		prover.obligateBorrowedAtExit(body)
	} else if statements := body.AsBlock().Statements.Nodes; !prover.executeStatements(statements) {
		end := body
		if count := len(statements); count > settings.EmptyLength {
			end = statements[count-singleArgument]
		}

		prover.obligateBorrowedAtExit(end)
	}

	prover.judgeSkippedLoops()
	analyzer.finish(prover)
}

// proveStatements checks the obligations of code that is not a function body:
// the top level of a module and class static blocks.
func (analyzer *Analyzer) proveStatements(
	file *shimast.SourceFile,
	name string,
	scope *shimast.Node,
	statements []*shimast.Node,
) {
	prover := analyzer.newProver(file, name, scope)
	prover.executeStatements(statements)
	prover.judgeSkippedLoops()
	analyzer.finish(prover)
}

// proveInitializer checks the obligations of a class field initializer.
func (analyzer *Analyzer) proveInitializer(file *shimast.SourceFile, property *shimast.Node) {
	prover := analyzer.newProver(file, "field "+nodeText(file, property.Name()), property.Initializer())

	initial := prover.value(property.Initializer())
	if property.Type() != nil {
		name := nodeText(file, property.Name())
		prover.obligateShape(analyzer.shapeOf(property.Type()), initial, place{
			node:      property.Initializer(),
			target:    target("initial value of field "+name, "", storesText+name, equalsText),
			path:      "",
			condition: nil,
			optional:  property.QuestionToken() != nil,
		})
	}

	prover.judgeSkippedLoops()
	analyzer.finish(prover)
}

func (prover *prover) bindParameter(parameter *shimast.Node) {
	declaration := parameter.AsParameterDeclaration()

	name := parameter.Name()
	if name == nil || name.Kind != shimast.KindIdentifier || declaration.Type == nil {
		return
	}

	symbol := prover.symbolOf(name)
	prover.bindBigInteger(declaration, symbol, name.Text())

	declared := prover.analyzer.shapeOf(declaration.Type)
	if symbol == nil || declared.kind == shapeAnything ||
		declared.kind == shapeScalar && declared.contract.DefinitionError != nil {
		return
	}

	prover.obligateDefault(declaration, declared, name.Text())

	if declaration.QuestionToken != nil {
		return
	}

	prover.declared[symbol] = declared
	prover.state[symbol] = prover.assumeFresh(declared, name.Text(), name)
	prover.escape(name.Text(), prover.state[symbol])
	prover.observeValue(name.Text(), prover.state[symbol])
	prover.recordBorrowed(declaration, declared, name.Text(), prover.state[symbol])
}

// recordBorrowed records a parameter without Owned whose value is an object
// or an array: with ownership it must have its declared type where the
// function returns.
func (prover *prover) recordBorrowed(
	declaration *shimast.ParameterDeclaration,
	declared *shape,
	name string,
	bound value,
) {
	if prover.analyzer.ownership && !prover.analyzer.isOwnedMarker(declaration.Type) &&
		(bound.object != nil || bound.array != nil) {
		prover.borrowed = append(prover.borrowed, borrowedParameter{declared: declared, name: name, value: bound})
	}
}

// obligateDefault records the obligations of the default value of a parameter.
func (prover *prover) obligateDefault(declaration *shimast.ParameterDeclaration, declared *shape, name string) {
	if declaration.Initializer == nil {
		return
	}

	prover.obligateShape(declared, prover.value(declaration.Initializer), place{
		node:      declaration.Initializer,
		target:    target("default value of parameter "+name, "", "defaults to", ""),
		path:      "",
		condition: nil,
		optional:  false,
	})
}

func (prover *prover) symbolOf(identifier *shimast.Node) *shimast.Symbol {
	return prover.analyzer.checker.GetSymbolAtLocation(identifier)
}

func (prover *prover) returnValue(expression *shimast.Node) {
	prover.obligateShape(prover.returnShape, prover.returned(expression), place{
		node:      expression,
		target:    target("return value", "", "returns", ""),
		path:      "",
		condition: nil,
		optional:  false,
	})
}

// returned is the value a returned expression gives the caller: the value it
// resolves to in a function that declares Promise<Type>.
func (prover *prover) returned(expression *shimast.Node) value {
	if prover.resolves {
		return prover.settled(expression, nil)
	}

	return prover.value(expression)
}
