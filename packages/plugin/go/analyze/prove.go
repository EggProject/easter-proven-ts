package analyze

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// opaqueValue is a value the prover does not analyse: the result of a call
// without a contract, a property read, a variable assigned in a loop. A
// disproof that depends on one is CP200, not CP100.
type opaqueValue struct {
	name string
	what string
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
	lending        map[*identity]bool
	name           string
	opaque         []opaqueValue
	observe        []smt.Observed
	hypothesisText []string
	hypotheses     []smt.Term
	path           []smt.Term
	obligations    []obligation
	declarations   []smt.Declaration
	// loops are the loops executed so far, in order.
	loops []*loop
	// borrowed are the parameters the function borrows, which must have their
	// declared types where it returns.
	borrowed []borrowedParameter
	fresh    int
	// epoch counts the calls and writes so far: a mutable field or array read
	// in an earlier epoch could have changed since.
	epoch int
	// unrolledPosition is the iteration bounded unrolling executes, or
	// notUnrolling.
	unrolledPosition int
	// readByIndex is set when an element is read at an index that is not a
	// literal.
	readByIndex bool
	// exposingUnanalysed is set while values are exposed to code the prover
	// does not analyse.
	exposingUnanalysed bool
	// resolves marks a function whose declared return type is Promise<Type>:
	// returnShape is Type, and a returned expression is proven by the value
	// it resolves to.
	resolves bool
}

func (analyzer *Analyzer) newProver(file *shimast.SourceFile, name string, scope *shimast.Node) *prover {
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
		path:           nil,
		fresh:          noVariables,
		epoch:          firstEpoch,
		obligating:     map[*shape]bool{},
		expressions:    nil,
		statements:     nil,
		loops:          nil,
		borrowed:       nil,
		lending:        nil,
		readByIndex:    false,

		exposingUnanalysed: false,

		unrolledPosition: notUnrolling,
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
	prover.opaque = append(prover.opaque, opaqueValue{name: term.Text, what: what})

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
	case primitiveString:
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

	prover := analyzer.newProver(file, functionName(function), function.Body())

	prover.returnShape, prover.resolves = returns.shape, returns.resolves
	for _, parameter := range function.Parameters() {
		prover.bindParameter(parameter)
	}

	body := function.Body()
	if body.Kind != shimast.KindBlock {
		prover.returnValue(body)
		prover.obligateBorrowedAtExit(body)
	} else if statements := body.AsBlock().Statements.Nodes; !prover.executeStatements(statements) {
		end := body
		if count := len(statements); count > emptyLength {
			end = statements[count-singleArgument]
		}

		prover.obligateBorrowedAtExit(end)
	}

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

	analyzer.finish(prover)
}

func (prover *prover) bindParameter(parameter *shimast.Node) {
	declaration := parameter.AsParameterDeclaration()

	name := parameter.Name()
	if name == nil || name.Kind != shimast.KindIdentifier || declaration.Type == nil {
		return
	}

	symbol := prover.symbolOf(name)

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

func copyState(state map[*shimast.Symbol]value) map[*shimast.Symbol]value {
	copied := make(map[*shimast.Symbol]value, len(state))
	maps.Copy(copied, state)

	return copied
}

// mergeState joins the states of the two branches of a condition.
func mergeState(condition smt.Term, whenTrue, whenFalse map[*shimast.Symbol]value) map[*shimast.Symbol]value {
	merged := map[*shimast.Symbol]value{}

	for symbol, left := range whenTrue {
		if right, found := whenFalse[symbol]; found {
			merged[symbol] = mergeValue(condition, left, right)
		}
	}

	return merged
}

// havoc forgets the value of every binding assigned anywhere in node: the
// code there may run any number of times, or stop at any point. The bindings
// are visited in the order they are declared, not in the random order of Go
// map iteration, so the new constants get the same names on every run.
func (prover *prover) havoc(node *shimast.Node, why string) {
	prover.epoch++
	assigned := assignedNames(node)

	for _, symbol := range inDeclarationOrder(prover.state) {
		current := prover.state[symbol]
		if !assigned[symbol.Name()] {
			continue
		}

		if current.isScalar() {
			prover.state[symbol] = prover.opaqueValue(current.term.Sort, symbol.Name()+" ("+why+")")
		} else {
			prover.state[symbol] = unknownValue()
		}
	}
}

// inDeclarationOrder returns the bindings of state ordered by the position of
// their declaration. Renaming an identifier does not change this order.
func inDeclarationOrder(state map[*shimast.Symbol]value) []*shimast.Symbol {
	return slices.SortedFunc(maps.Keys(state), func(left, right *shimast.Symbol) int {
		return cmp.Compare(declarationPosition(left), declarationPosition(right))
	})
}

// declarationPosition is where the declaration of a binding starts.
func declarationPosition(symbol *shimast.Symbol) int {
	if declaration := symbol.ValueDeclaration(); declaration != nil {
		return declaration.Pos()
	}

	return noPosition
}

// executeStatements runs statements in order and reports whether every path
// through them stopped (return, throw, break or continue).
func (prover *prover) executeStatements(statements []*shimast.Node) bool {
	return slices.ContainsFunc(statements, prover.executeStatement)
}

func (prover *prover) executeStatement(statement *shimast.Node) bool {
	if execute, found := prover.statements[statement.Kind]; found {
		return execute(statement)
	}

	prover.executeUnknown(statement)

	return false
}

// statementExecutors executes each statement the prover models and reports
// whether every path through it stopped. Declarations and empty statements
// have no effect on the values.
func (prover *prover) statementExecutors() map[shimast.Kind]func(statement *shimast.Node) bool {
	noEffect := func(*shimast.Node) bool { return false }
	stops := func(*shimast.Node) bool { return true }

	return map[shimast.Kind]func(statement *shimast.Node) bool{
		shimast.KindEmptyStatement:          noEffect,
		shimast.KindFunctionDeclaration:     noEffect,
		shimast.KindClassDeclaration:        noEffect,
		shimast.KindInterfaceDeclaration:    noEffect,
		shimast.KindTypeAliasDeclaration:    noEffect,
		shimast.KindImportDeclaration:       noEffect,
		shimast.KindImportEqualsDeclaration: noEffect,
		shimast.KindDebuggerStatement:       noEffect,
		shimast.KindBreakStatement:          stops,
		shimast.KindContinueStatement:       stops,
		shimast.KindReturnStatement: func(statement *shimast.Node) bool {
			if expression := statement.AsReturnStatement().Expression; expression != nil {
				prover.returnValue(expression)
			}

			prover.obligateBorrowedAtExit(statement)

			return true
		},
		shimast.KindThrowStatement: func(statement *shimast.Node) bool {
			prover.value(statement.AsThrowStatement().Expression)

			return true
		},
		shimast.KindBlock: func(statement *shimast.Node) bool {
			return prover.executeStatements(statement.AsBlock().Statements.Nodes)
		},
		shimast.KindIfStatement: func(statement *shimast.Node) bool {
			return prover.executeIf(statement.AsIfStatement())
		},
		shimast.KindVariableStatement: func(statement *shimast.Node) bool {
			prover.declare(statement.AsVariableStatement().DeclarationList)

			return false
		},
		shimast.KindExpressionStatement: func(statement *shimast.Node) bool {
			prover.value(statement.AsExpressionStatement().Expression)

			return false
		},
		shimast.KindTryStatement: func(statement *shimast.Node) bool {
			return prover.executeTry(statement.AsTryStatement())
		},
		shimast.KindForOfStatement: prover.executeLoopStatement,
		shimast.KindForStatement:   prover.executeLoopStatement,
		shimast.KindWhileStatement: prover.executeLoopStatement,
		shimast.KindDoStatement:    prover.executeLoopStatement,
	}
}

func (prover *prover) executeIf(statement *shimast.IfStatement) bool {
	condition := prover.condition(statement.Expression)
	before, path := copyState(prover.state), prover.path
	prover.path = appendTerm(path, condition)
	thenStopped := prover.executeStatement(statement.ThenStatement)
	thenState := prover.state
	prover.state, prover.path = copyState(before), appendTerm(path, smt.Not(condition))

	elseStopped := false
	if statement.ElseStatement != nil {
		elseStopped = prover.executeStatement(statement.ElseStatement)
	}

	elseState := prover.state

	switch {
	case thenStopped && elseStopped:
		prover.path = path

		return true
	case thenStopped:
		prover.state, prover.path = elseState, appendTerm(path, smt.Not(condition))
	case elseStopped:
		prover.state, prover.path = thenState, appendTerm(path, condition)
	default:
		prover.state, prover.path = mergeState(condition, thenState, elseState), path
	}

	return false
}

// executeTry runs the try block; the catch block starts from a state where
// everything the try block assigns is unknown, because the exception can come
// from any point. A finally block runs with everything assigned anywhere in
// the statement unknown.
func (prover *prover) executeTry(statement *shimast.TryStatement) bool {
	before, path := copyState(prover.state), prover.path
	tryStopped := prover.executeStatements(statement.TryBlock.AsBlock().Statements.Nodes)
	tried := branch{state: prover.state, stopped: tryStopped}
	stopped := tryStopped

	if statement.CatchClause != nil {
		prover.state, prover.path = copyState(before), path
		stopped = prover.executeCatch(statement, tried)
	}

	prover.path = path
	if statement.FinallyBlock != nil {
		return prover.executeFinally(statement, before) || stopped
	}

	return stopped
}

// branch is where a block of statements left the bindings, and whether every
// path through it stopped.
type branch struct {
	state   map[*shimast.Symbol]value
	stopped bool
}

// executeCatch runs the catch block from a state where everything the try
// block assigns is unknown, joins its state with the state after the try
// block, and reports whether both stopped.
func (prover *prover) executeCatch(statement *shimast.TryStatement, tried branch) bool {
	prover.havoc(statement.TryBlock, "assigned in a try block")
	catchStopped := prover.executeStatements(statement.CatchClause.AsCatchClause().Block.AsBlock().Statements.Nodes)
	caught := branch{state: prover.state, stopped: catchStopped}

	switch {
	case tried.stopped && caught.stopped:
	case tried.stopped:
		prover.state = caught.state
	case caught.stopped:
		prover.state = tried.state
	default:
		threw := prover.opaqueValue(smt.Boolean, "whether the try block threw")
		prover.state = mergeState(threw.term, caught.state, tried.state)
	}

	return tried.stopped && caught.stopped
}

// executeFinally runs the finally block with everything assigned anywhere in
// the try statement unknown, and reports whether every path through it
// stopped. Otherwise the state after the try statement is the state before
// the finally block, without what the finally block assigns.
func (prover *prover) executeFinally(statement *shimast.TryStatement, before map[*shimast.Symbol]value) bool {
	after := prover.state
	prover.state = copyState(before)
	prover.havoc(statement.AsNode(), "assigned in a try statement")

	if prover.executeStatements(statement.FinallyBlock.AsBlock().Statements.Nodes) {
		return true
	}

	prover.state = after
	prover.havoc(statement.FinallyBlock, "assigned in a finally block")

	return false
}

// loopVariable returns the identifier a for...of declares, or nil when the
// loop assigns an existing binding or destructures.
func loopVariable(initializer *shimast.Node) *shimast.Node {
	if initializer.Kind != shimast.KindVariableDeclarationList {
		return nil
	}

	declarations := initializer.AsVariableDeclarationList().Declarations.Nodes
	if len(declarations) != singleDeclaration || declarations[firstElement].Name().Kind != shimast.KindIdentifier {
		return nil
	}

	return declarations[firstElement].Name()
}

// iteratedElement is an arbitrary element of an array, with the facts it
// satisfies; for anything else it is an unanalysed value of the type of node.
func (prover *prover) iteratedElement(iterable value, node *shimast.Node, what string) (value, []smt.Term) {
	if iterable.array != nil {
		return prover.anyElement(iterable.array, node, what)
	}

	return prover.opaqueOf(node, what), nil
}

// executeUnknown handles every other statement (loops, switch, labels): the
// bindings it assigns become unknown first, then its parts are executed for
// their obligations, each from that state and without the guards of the
// statement itself; afterwards the state is the same unknown state.
func (prover *prover) executeUnknown(statement *shimast.Node) {
	prover.executeUnknownBecause(statement, "assigned in a loop or another statement the prover does not analyse")
}

// executeUnknownBecause is executeUnknown with the reason the bindings the
// statement assigns are unknown.
func (prover *prover) executeUnknownBecause(statement *shimast.Node, why string) {
	prover.declareLoopInitializer(statement)
	prover.havoc(statement, why)
	before, path := copyState(prover.state), prover.path

	statement.ForEachChild(func(child *shimast.Node) bool {
		prover.state, prover.path = copyState(before), path

		switch child.Kind {
		case shimast.KindVariableDeclarationList:
		case shimast.KindCaseBlock:
			for _, clause := range child.AsCaseBlock().Clauses.Nodes {
				prover.state, prover.path = copyState(before), path
				clause.ForEachChild(prover.executePart)
			}
		default:
			prover.executePart(child)
		}

		return false
	})

	prover.state, prover.path = before, path
}

// declareLoopInitializer binds the variables a for statement declares.
func (prover *prover) declareLoopInitializer(statement *shimast.Node) {
	if statement.Kind != shimast.KindForStatement {
		return
	}

	if initializer := statement.AsForStatement().Initializer; initializer != nil &&
		initializer.Kind == shimast.KindVariableDeclarationList {
		prover.declare(initializer)
	}
}

// executePart executes a statement, or evaluates an expression, that is a
// part of a statement the prover does not analyse. It returns false so that
// ForEachChild visits every part.
func (prover *prover) executePart(part *shimast.Node) bool {
	if isStatement(part) {
		prover.executeStatement(part)
	} else {
		prover.value(part)
	}

	return false
}

// declare binds the variables of a declaration list. A variable whose type
// is a contract gets an obligation for its initial value.
func (prover *prover) declare(list *shimast.Node) {
	for _, declaration := range list.AsVariableDeclarationList().Declarations.Nodes {
		prover.declareVariable(declaration)
	}
}

func (prover *prover) declareVariable(declaration *shimast.Node) {
	variable := declaration.AsVariableDeclaration()

	initial := unknownValue()
	if variable.Initializer != nil {
		initial = prover.value(variable.Initializer)
	}

	name := declaration.Name()
	if name.Kind != shimast.KindIdentifier {
		prover.declarePattern(variable, initial)

		return
	}

	symbol := prover.symbolOf(name)
	if symbol == nil {
		return
	}

	declared := anythingShape()
	if variable.Type != nil {
		declared = prover.analyzer.shapeOf(variable.Type)
		prover.obligateDeclared(variable, symbol, name.Text(), declared, initial)
	}

	if !isConstantDeclaration(declaration) || prover.unstable[name.Text()] {
		initial = prover.bound(initial, declared, name.Text())
	}

	prover.escape(name.Text(), initial)
	prover.state[symbol] = initial
}

// declarePattern binds the names of a destructuring declaration. Its value
// is stored in a place of the declared type, which can be an alias without
// the contract.
func (prover *prover) declarePattern(variable *shimast.VariableDeclaration, initial value) {
	if variable.Type != nil {
		prover.exposeTo(prover.analyzer.shapeOf(variable.Type), initial)
	}

	prover.bindPattern(variable.Name(), initial)
}

// bound is a value stored in a binding that can be reassigned, or that is
// mentioned other than by reads (passed to a call, aliased, changed): a new
// array or object literal can from then on change, so after a call or a
// write only its declared type is known.
func (prover *prover) bound(initial value, declared *shape, name string) value {
	if initial.array != nil && !initial.array.mutable && (declared.kind != shapeArray || !declared.readonly) {
		initial.array = prover.boundArray(initial.array, declared, name)
	}

	if initial.object != nil && initial.object.isLiteral && !initial.object.mutable {
		mutable := *initial.object
		mutable.mutable, mutable.epoch, mutable.label = true, prover.epoch, name

		if declared.kind == shapeObject {
			mutable.shape = declared
		}

		initial.object = &mutable
	}

	return initial
}

// boundArray is an array that can change from now on: after a call or a
// write only its declared element type is known.
func (prover *prover) boundArray(handle *arrayHandle, declared *shape, name string) *arrayHandle {
	mutable := *handle
	mutable.mutable, mutable.fresh, mutable.epoch, mutable.label = true, false, prover.epoch, name

	if declared.kind == shapeArray {
		mutable.element = declared.element()
	}

	return &mutable
}

// obligateDeclared records the obligations of the initial value of a
// variable declared with a type.
func (prover *prover) obligateDeclared(
	variable *shimast.VariableDeclaration,
	symbol *shimast.Symbol,
	name string,
	declared *shape,
	initial value,
) {
	prover.declared[symbol] = declared

	if variable.Initializer == nil {
		return
	}

	prover.obligateShape(declared, initial, place{
		node:      variable.Initializer,
		target:    target("initial value of variable "+name, "", storesText+name, equalsText),
		path:      "",
		condition: nil,
		optional:  false,
	})
}

func appendTerm(path []smt.Term, terms ...smt.Term) []smt.Term {
	extended := make([]smt.Term, len(path), len(path)+len(terms))
	copy(extended, path)

	return append(extended, terms...)
}

// outerAssertion returns the outermost type assertion (value as Type,
// <Type> value, not as const) among the parentheses, non-null assertions and
// satisfies expressions around a value, or nil.
func outerAssertion(node *shimast.Node) *shimast.Node {
	for {
		switch {
		case assertedType(node) != nil:
			return node
		case node.Kind == shimast.KindParenthesizedExpression || node.Kind == shimast.KindNonNullExpression ||
			node.Kind == shimast.KindSatisfiesExpression || node.Kind == shimast.KindAsExpression ||
			node.Kind == shimast.KindTypeAssertionExpression:
			node = node.Expression()
		default:
			return nil
		}
	}
}

func skipOuter(node *shimast.Node) *shimast.Node {
	for {
		switch node.Kind {
		case shimast.KindParenthesizedExpression:
			node = node.AsParenthesizedExpression().Expression
		case shimast.KindAsExpression,
			shimast.KindSatisfiesExpression,
			shimast.KindNonNullExpression,
			shimast.KindTypeAssertionExpression:
			// Type assertions do not change the value. They get no special
			// handling: the value is proven or checked like any other.
			node = node.Expression()
		default:
			return node
		}
	}
}

// condition evaluates a branch condition. A condition that is not a boolean
// (truthiness of a number, a string or an object) is an unanalysed boolean.
func (prover *prover) condition(node *shimast.Node) smt.Term {
	result := prover.value(node)

	switch {
	case result.isScalar() && result.term.Sort == smt.Boolean:
		return smt.And(smt.Not(absentTerm(result)), result.term)
	case result.object != nil || result.array != nil:
		// An object or array is truthy; undefined is not.
		return smt.Not(absentTerm(result))
	default:
		return prover.opaqueValue(smt.Boolean, "truthiness of "+nodeText(prover.file, node)).term
	}
}

// value evaluates an expression: its obligations are recorded, its effects on
// local bindings are applied, and its value is returned.
func (prover *prover) value(node *shimast.Node) value {
	if assertion := outerAssertion(node); assertion != nil {
		result := prover.value(assertion.Expression())
		prover.exposeTo(prover.analyzer.shapeOf(assertedType(assertion)), result)

		return result
	}

	node = skipOuter(node)
	if evaluate, found := prover.expressions[node.Kind]; found {
		return evaluate(node)
	}

	prover.walk(node)
	prover.epoch++

	return prover.opaqueOf(node, nodeText(prover.file, node))
}

// expressionEvaluators evaluates each expression the prover models.
// Functions and classes are analysed as functions of their own.
func (prover *prover) expressionEvaluators() map[shimast.Kind]func(node *shimast.Node) value {
	literal := func(node *shimast.Node) value { return scalarValue(smt.StringLiteral(node.Text())) }
	ownFunction := func(*shimast.Node) value { return unknownValue() }

	return map[shimast.Kind]func(node *shimast.Node) value{
		shimast.KindNumericLiteral:                prover.numericLiteral,
		shimast.KindStringLiteral:                 literal,
		shimast.KindNoSubstitutionTemplateLiteral: literal,
		shimast.KindTrueKeyword: func(*shimast.Node) value {
			return scalarValue(smt.BooleanLiteral(true))
		},
		shimast.KindFalseKeyword: func(*shimast.Node) value {
			return scalarValue(smt.BooleanLiteral(false))
		},
		shimast.KindIdentifier:               prover.read,
		shimast.KindPrefixUnaryExpression:    prover.prefixUnary,
		shimast.KindPostfixUnaryExpression:   prover.postfixUnary,
		shimast.KindBinaryExpression:         prover.binary,
		shimast.KindConditionalExpression:    prover.conditional,
		shimast.KindPropertyAccessExpression: prover.propertyAccess,
		shimast.KindElementAccessExpression:  prover.elementAccess,
		shimast.KindCallExpression:           prover.call,
		shimast.KindNewExpression:            prover.call,
		shimast.KindArrayLiteralExpression:   prover.arrayLiteral,
		shimast.KindObjectLiteralExpression:  prover.objectLiteral,
		shimast.KindDeleteExpression:         prover.deleteExpression,
		shimast.KindAwaitExpression:          prover.awaitExpression,
		shimast.KindArrowFunction:            ownFunction,
		shimast.KindFunctionExpression:       ownFunction,
		shimast.KindClassExpression:          ownFunction,
	}
}

// deleteExpression evaluates delete object.name: the object changes without a
// proof, so its facts are unknown from now on.
func (prover *prover) deleteExpression(node *shimast.Node) value {
	operand := skipOuter(node.Expression())
	if operand.Kind == shimast.KindPropertyAccessExpression || operand.Kind == shimast.KindElementAccessExpression {
		prover.exposeValue(prover.value(operand.Expression()))
	} else {
		prover.value(operand)
	}

	prover.epoch++

	return prover.opaqueOf(node, nodeText(prover.file, node))
}

func (prover *prover) numericLiteral(node *shimast.Node) value {
	number, parseError := parseNumericLiteral(node.Text())
	if parseError != nil {
		return prover.opaqueOf(node, nodeText(prover.file, node))
	}

	return scalarValue(smt.Number(number))
}

func (prover *prover) postfixUnary(node *shimast.Node) value {
	unary := node.AsPostfixUnaryExpression()
	old := prover.value(unary.Operand)
	prover.increment(unary.Operand, unary.Operator, old)

	return old
}

// walk evaluates every child expression of a construct the prover does not
// model, so that the obligations and assignments inside it are not missed.
func (prover *prover) walk(node *shimast.Node) {
	node.ForEachChild(func(child *shimast.Node) bool {
		if !shimast.IsFunctionLike(child) && child.Kind != shimast.KindClassExpression && !isTypeNode(child) {
			prover.value(child)
		}

		return false
	})
}

func (prover *prover) read(identifier *shimast.Node) value {
	return prover.readSymbol(identifier, prover.symbolOf(identifier))
}

// readShorthand reads the variable a shorthand property { name } names.
func (prover *prover) readShorthand(property *shimast.Node) value {
	return prover.readSymbol(property.Name(), prover.analyzer.checker.GetShorthandAssignmentValueSymbol(property))
}

// readSymbol reads the binding symbol an identifier refers to.
func (prover *prover) readSymbol(identifier *shimast.Node, symbol *shimast.Symbol) value {
	name := identifier.Text()
	if prover.volatile[name] {
		return prover.opaqueOf(identifier, name+" (assigned in a nested function)")
	}

	if current, found := prover.state[symbol]; found && symbol != nil {
		return current
	}

	if global, found := prover.globalNumber(identifier); found {
		return global
	}

	if prover.isUndefinedIdentifier(identifier) {
		return absentValue()
	}

	if symbol != nil && isConstant(symbol) {
		return prover.outerConstant(identifier, symbol)
	}

	return prover.opaqueOf(identifier, name+" (declared outside this function)")
}

// globalNumber is the value of the global NaN or Infinity of the standard
// library.
func (prover *prover) globalNumber(identifier *shimast.Node) (value, bool) {
	if !prover.analyzer.isGlobalLibrary(identifier) {
		return unknownValue(), false
	}

	globals := map[string]float64{"NaN": math.NaN(), "Infinity": math.Inf(positiveSign)}

	number, found := globals[identifier.Text()]
	if !found {
		return unknownValue(), false
	}

	return scalarValue(smt.Number(number)), true
}

// outerConstant is a constant declared outside the function: an unanalysed
// value, the same one at every read.
func (prover *prover) outerConstant(identifier *shimast.Node, symbol *shimast.Symbol) value {
	if cached, found := prover.outerConstants[symbol]; found {
		return cached
	}

	cached := prover.opaqueOf(identifier, identifier.Text()+" (declared outside this function)")
	prover.outerConstants[symbol] = cached

	return cached
}

func isConstant(symbol *shimast.Symbol) bool {
	declaration := symbol.ValueDeclaration()

	return declaration != nil && declaration.Kind == shimast.KindVariableDeclaration &&
		isConstantDeclaration(declaration)
}

// isConstantDeclaration reports whether a variable declaration is in a const
// declaration list.
func isConstantDeclaration(declaration *shimast.Node) bool {
	return declaration.Parent != nil && declaration.Parent.Flags&shimast.NodeFlagsConst != noFlags
}

func (prover *prover) prefixUnary(node *shimast.Node) value {
	unary := node.AsPrefixUnaryExpression()

	operand := prover.value(unary.Operand)
	if unary.Operator == shimast.KindPlusPlusToken || unary.Operator == shimast.KindMinusMinusToken {
		return prover.increment(unary.Operand, unary.Operator, operand)
	}

	if operand.isScalar() {
		if result, found := unaryOperation(unary.Operator, operand.term); found {
			return scalarValue(result)
		}
	}

	return prover.opaqueOf(node, nodeText(prover.file, node))
}

// unaryOperation encodes unary -, unary + and ! on a known operand.
func unaryOperation(operator shimast.Kind, operand smt.Term) (smt.Term, bool) {
	switch {
	case operator == shimast.KindMinusToken && operand.Sort == smt.Float:
		return smt.Negate(operand), true
	case operator == shimast.KindPlusToken && operand.Sort == smt.Float:
		return operand, true
	case operator == shimast.KindExclamationToken && operand.Sort == smt.Boolean:
		return smt.Not(operand), true
	default:
		return operand, false
	}
}

// increment applies ++ or -- to target and returns the new value.
func (prover *prover) increment(target *shimast.Node, operator shimast.Kind, old value) value {
	updated := unknownValue()

	if old.isScalar() && old.term.Sort == smt.Float {
		operation := addition
		if operator == shimast.KindMinusMinusToken {
			operation = subtraction
		}

		updated = scalarValue(smt.Arithmetic(operation, old.term, smt.Number(incrementStep)))
	}

	prover.assign(target, updated)

	return updated
}

// assign stores a value in an assignment target. A binding, field or element
// declared with a type gets the obligations of that type for the stored value.
func (prover *prover) assign(assigned *shimast.Node, stored value) {
	assigned = skipOuter(assigned)
	if assigned.Kind != shimast.KindIdentifier {
		prover.assignMember(assigned, stored)

		return
	}

	symbol := prover.symbolOf(assigned)
	if symbol == nil {
		return
	}

	declared, found := prover.declared[symbol]
	if found {
		prover.obligateShape(declared, stored, place{
			node:      assigned.Parent,
			target:    target("value assigned to "+assigned.Text(), "", storesText+assigned.Text(), equalsText),
			path:      "",
			condition: nil,
			optional:  false,
		})
	} else {
		declared = anythingShape()
	}

	if _, local := prover.state[symbol]; local {
		prover.state[symbol] = prover.bound(stored, declared, assigned.Text())
		prover.escape(assigned.Text(), stored)
	}
}

// arithmeticOperators maps the JavaScript arithmetic operators to their
// SMT operation.
func arithmeticOperators() map[shimast.Kind]string {
	return map[shimast.Kind]string{
		shimast.KindPlusToken: addition, shimast.KindMinusToken: subtraction,
		shimast.KindAsteriskToken: multiplication, shimast.KindSlashToken: division,
	}
}

// compoundOperators maps the compound assignments to their arithmetic.
func compoundOperators() map[shimast.Kind]string {
	return map[shimast.Kind]string{
		shimast.KindPlusEqualsToken: addition, shimast.KindMinusEqualsToken: subtraction,
		shimast.KindAsteriskEqualsToken: multiplication, shimast.KindSlashEqualsToken: division,
	}
}

// relationOperators maps the JavaScript relational operators to their
// comparison.
func relationOperators() map[shimast.Kind]string {
	return map[shimast.Kind]string{
		shimast.KindLessThanToken:          "<",
		shimast.KindLessThanEqualsToken:    "<=",
		shimast.KindGreaterThanToken:       ">",
		shimast.KindGreaterThanEqualsToken: ">=",
	}
}

func (prover *prover) binary(node *shimast.Node) value {
	expression := node.AsBinaryExpression()

	switch expression.OperatorToken.Kind {
	case shimast.KindEqualsToken:
		stored := prover.value(expression.Right)
		prover.assign(expression.Left, stored)

		return stored
	case shimast.KindCommaToken:
		prover.value(expression.Left)

		return prover.value(expression.Right)
	case shimast.KindAmpersandAmpersandToken, shimast.KindBarBarToken:
		return prover.logical(node)
	default:
		if isAssignmentOperator(expression.OperatorToken.Kind) {
			return prover.compoundAssignment(node)
		}

		return prover.operation(node)
	}
}

// compoundAssignment evaluates +=, -=, *= and /=; any other compound
// assignment stores an unknown value.
func (prover *prover) compoundAssignment(node *shimast.Node) value {
	expression := node.AsBinaryExpression()

	operation, modelled := compoundOperators()[expression.OperatorToken.Kind]
	if !modelled {
		prover.value(expression.Right)
		prover.assign(expression.Left, unknownValue())

		return prover.opaqueOf(node, nodeText(prover.file, node))
	}

	left := prover.value(expression.Left)
	right := prover.value(expression.Right)

	stored := unknownValue()
	if left.isScalar() && right.isScalar() {
		stored = prover.arithmetic(node, operation, left.term, right.term)
	}

	prover.assign(expression.Left, stored)

	return stored
}

// operation evaluates a binary operator without side effects of its own.
func (prover *prover) operation(node *shimast.Node) value {
	expression := node.AsBinaryExpression()
	operator := expression.OperatorToken.Kind

	left := prover.value(expression.Left)

	right := prover.value(expression.Right)
	if comparison, found := undefinedComparison(operator, left, right); found {
		return scalarValue(comparison)
	}

	if !left.isScalar() || !right.isScalar() {
		return prover.opaqueOf(node, nodeText(prover.file, node))
	}

	if operation, found := arithmeticOperators()[operator]; found {
		return prover.arithmetic(node, operation, left.term, right.term)
	}

	relation, found := relationOperators()[operator]
	if found && left.term.Sort == smt.Float && right.term.Sort == smt.Float {
		return scalarValue(smt.Compare(relation, left.term, right.term))
	}

	if equality, found := equalityOperators()[operator]; found {
		return scalarValue(equality(left.term, right.term))
	}

	return prover.opaqueOf(node, nodeText(prover.file, node))
}

// undefinedComparison evaluates value === undefined and value !== undefined
// (and == and !=, since no known value is null) for a known value.
func undefinedComparison(operator shimast.Kind, left, right value) (smt.Term, bool) {
	var none smt.Term

	if isUndefined(left) {
		left, right = right, left
	}

	isKnown := left.isScalar() || left.object != nil || left.array != nil
	if !isUndefined(right) || !isKnown {
		return none, false
	}

	switch operator {
	case shimast.KindEqualsEqualsEqualsToken, shimast.KindEqualsEqualsToken:
		return absentTerm(left), true
	case shimast.KindExclamationEqualsEqualsToken, shimast.KindExclamationEqualsToken:
		return smt.Not(absentTerm(left)), true
	default:
		return none, false
	}
}

// isUndefined reports whether a value is undefined itself.
func isUndefined(current value) bool {
	return !current.isScalar() && current.object == nil && current.array == nil && current.mayBeAbsent() &&
		current.absent.Text == trueText
}

// equalityOperators maps === and !== to their encoding.
func equalityOperators() map[shimast.Kind]func(left, right smt.Term) smt.Term {
	return map[shimast.Kind]func(left, right smt.Term) smt.Term{
		shimast.KindEqualsEqualsEqualsToken:      strictEqual,
		shimast.KindExclamationEqualsEqualsToken: strictNotEqual,
	}
}

// strictEqual evaluates ===. Values of different types are never strictly
// equal.
func strictEqual(left, right smt.Term) smt.Term {
	if left.Sort != right.Sort {
		return smt.BooleanLiteral(false)
	}

	if left.Sort == smt.Float {
		return smt.Compare("===", left, right)
	}

	return smt.Equal(left, right)
}

// strictNotEqual evaluates !==, the negation of ===.
func strictNotEqual(left, right smt.Term) smt.Term {
	if left.Sort != right.Sort {
		return smt.BooleanLiteral(true)
	}

	return smt.Not(strictEqual(left, right))
}

// arithmetic encodes + - * / on two numbers, and + on two strings.
func (prover *prover) arithmetic(node *shimast.Node, operation string, left, right smt.Term) value {
	switch {
	case left.Sort == smt.Float && right.Sort == smt.Float:
		return scalarValue(smt.Arithmetic(operation, left, right))
	case operation == addition && left.Sort == smt.String && right.Sort == smt.String:
		return scalarValue(smt.Concatenate(left, right))
	}

	return prover.opaqueOf(node, nodeText(prover.file, node))
}

// logical evaluates && and ||. The right operand runs only when the left one
// lets it, so its obligations get that guard.
func (prover *prover) logical(node *shimast.Node) value {
	expression := node.AsBinaryExpression()
	and := expression.OperatorToken.Kind == shimast.KindAmpersandAmpersandToken
	left := prover.value(expression.Left)
	path := prover.path

	if left.isScalar() && left.term.Sort == smt.Boolean {
		guard := left.term
		if !and {
			guard = smt.Not(guard)
		}

		prover.path = appendTerm(path, guard)
	}

	before := copyState(prover.state)
	right := prover.value(expression.Right)
	after := prover.state

	prover.path = path
	if !left.isScalar() || left.term.Sort != smt.Boolean || !right.isScalar() || right.term.Sort != smt.Boolean {
		prover.state = mergeState(
			prover.opaqueValue(smt.Boolean, "whether "+nodeText(prover.file, expression.Right)+" ran").term,
			after,
			before,
		)

		return prover.opaqueOf(node, nodeText(prover.file, node))
	}

	if and {
		prover.state = mergeState(left.term, after, before)

		return scalarValue(smt.And(left.term, right.term))
	}

	prover.state = mergeState(left.term, before, after)

	return scalarValue(smt.Or(left.term, right.term))
}

func (prover *prover) conditional(node *shimast.Node) value {
	expression := node.AsConditionalExpression()
	condition := prover.condition(expression.Condition)
	before, path := copyState(prover.state), prover.path
	prover.path = appendTerm(path, condition)
	whenTrue := prover.value(expression.WhenTrue)
	trueState := prover.state
	prover.state, prover.path = copyState(before), appendTerm(path, smt.Not(condition))
	whenFalse := prover.value(expression.WhenFalse)

	prover.state, prover.path = mergeState(condition, trueState, prover.state), path
	if whenTrue.isScalar() && whenFalse.isScalar() && whenTrue.term.Sort == whenFalse.term.Sort {
		return scalarValue(smt.IfThenElse(condition, whenTrue.term, whenFalse.term))
	}

	return prover.opaqueOf(node, nodeText(prover.file, node))
}

func (prover *prover) propertyAccess(node *shimast.Node) value {
	access := node.AsPropertyAccessExpression()

	object := prover.value(access.Expression)
	if access.QuestionDotToken != nil || access.Name() == nil {
		return prover.opaqueOf(node, nodeText(prover.file, node))
	}

	name := access.Name().Text()

	switch {
	case name == lengthProperty && object.isScalar() && object.term.Sort == smt.String:
		return scalarValue(smt.Length(object.term))
	case name == lengthProperty && object.array != nil:
		return scalarValue(prover.snapshotOf(object.array).length)
	case object.object != nil:
		return prover.readField(object.object, name, node)
	default:
		return prover.opaqueOf(node, nodeText(prover.file, node))
	}
}

// literalIndex returns the array index a value is when it is a number
// literal (written in place or held by a constant), or false.
func literalIndex(index value) (int, bool) {
	position, found := index.term.NumberLiteral()
	if !found || position != math.Trunc(position) || position < firstElement || position > longestLength {
		return firstElement, false
	}

	return int(position), true
}

// lengthProperty is the property every string and array has.
const lengthProperty = "length"

// elementAccess reads values[index] for a literal index, and object["name"].
func (prover *prover) elementAccess(node *shimast.Node) value {
	access := node.AsElementAccessExpression()
	object := prover.value(access.Expression)
	index := skipOuter(access.ArgumentExpression)

	if access.QuestionDotToken == nil && object.object != nil && index.Kind == shimast.KindStringLiteral {
		return prover.readField(object.object, index.Text(), node)
	}

	indexValue := prover.value(access.ArgumentExpression)
	if access.QuestionDotToken != nil || object.array == nil {
		return prover.opaqueOf(node, nodeText(prover.file, node)+" (index not proven in bounds)")
	}

	return prover.elementAt(object.array, indexValue, node)
}

// elementAt reads values[index]: at a literal index, at a number, or as an
// unanalysed value for any other index.
func (prover *prover) elementAt(handle *arrayHandle, index value, node *shimast.Node) value {
	if position, found := literalIndex(index); found {
		return prover.indexRead(handle, position, node)
	}

	if index.isScalar() && index.term.Sort == smt.Float {
		return prover.symbolicIndexRead(handle, index, node)
	}

	return prover.opaqueOf(node, nodeText(prover.file, node)+" (index not proven in bounds)")
}
