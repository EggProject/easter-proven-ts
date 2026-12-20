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

// value is what the prover knows about the value of an expression: an SMT
// term for a number, string or boolean, the element facts of a tracked array,
// or nothing (objects, undefined, functions).
type value struct {
	array  *arrayFacts
	term   smt.Term
	scalar bool
}

// arrayFacts describes a tracked array: a const array that is only read by
// the function (see stableArrays). element returns the hypotheses that hold
// for any element; it is nil when nothing is known about the elements.
type arrayFacts struct {
	element func(element smt.Term) []smt.Term
	length  int
}

func scalarValue(term smt.Term) value { return value{array: nil, term: term, scalar: true} }

// unknownValue is a value the prover knows nothing about.
func unknownValue() value {
	var unknown value

	return unknown
}

func arrayValue(facts *arrayFacts) value {
	var tracked value

	tracked.array = facts

	return tracked
}

// untrackedArray is an array whose elements are not known.
func untrackedArray() value { return arrayValue(&arrayFacts{element: nil, length: unknownLength}) }

// obligation is one value that must satisfy a condition: a return value, an
// argument passed to a parameter, or a value stored in an annotated variable.
type obligation struct {
	term      smt.Term
	node      *shimast.Node
	condition *Contract
	what      string
	shows     string
	path      []smt.Term
}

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
	expressions     map[shimast.Kind]func(node *shimast.Node) value
	file            *shimast.SourceFile
	returnCondition *Contract
	analyzer        *Analyzer
	unstableArrays  map[string]bool
	volatile        map[string]bool
	outerConstants  map[*shimast.Symbol]value
	declared        map[*shimast.Symbol]*Contract
	state           map[*shimast.Symbol]value
	statements      map[shimast.Kind]func(statement *shimast.Node) bool
	name            string
	opaque          []opaqueValue
	observe         []smt.Observed
	hypothesisText  []string
	hypotheses      []smt.Term
	path            []smt.Term
	obligations     []obligation
	declarations    []smt.Declaration
	fresh           int
}

func (analyzer *Analyzer) newProver(file *shimast.SourceFile, name string, scope *shimast.Node) *prover {
	names := scanScope(scope)
	prover := &prover{
		analyzer:        analyzer,
		file:            file,
		name:            name,
		state:           map[*shimast.Symbol]value{},
		declared:        map[*shimast.Symbol]*Contract{},
		outerConstants:  map[*shimast.Symbol]value{},
		volatile:        names.volatile,
		unstableArrays:  names.unstableArrays,
		returnCondition: nil,
		declarations:    nil,
		obligations:     nil,
		opaque:          nil,
		observe:         nil,
		hypothesisText:  nil,
		hypotheses:      nil,
		path:            nil,
		fresh:           noVariables,
		expressions:     nil,
		statements:      nil,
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

// sortOfType maps the TypeScript type of an expression to an SMT sort.
func (analyzer *Analyzer) sortOfType(node *shimast.Node) (smt.Sort, bool) {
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
// returns against its return contract, the arguments it passes to parameters
// with contracts, and the values it stores in variables with contracts.
func (analyzer *Analyzer) proveFunction(file *shimast.SourceFile, function *shimast.Node, returnCondition *Contract) {
	prover := analyzer.newProver(file, functionName(function), function.Body())

	prover.returnCondition = returnCondition
	for _, parameter := range function.Parameters() {
		prover.bindParameter(parameter)
	}

	body := function.Body()

	switch {
	case body.Kind == shimast.KindBlock:
		prover.executeStatements(body.AsBlock().Statements.Nodes)
	case returnCondition != nil:
		prover.returnValue(body)
	default:
		prover.value(body)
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
		if condition := analyzer.conditionOf(property.Type()); condition != nil && initial.scalar {
			prover.obligate(
				property.Initializer(),
				condition,
				initial.term,
				"initial value of field "+nodeText(file, property.Name()),
				"stores =",
			)
		}
	}

	analyzer.finish(prover)
}

func (prover *prover) bindParameter(parameter *shimast.Node) {
	declaration := parameter.AsParameterDeclaration()

	name := parameter.Name()
	if name == nil || name.Kind != shimast.KindIdentifier || declaration.Type == nil ||
		declaration.DotDotDotToken != nil {
		return
	}

	symbol := prover.symbolOf(name)

	condition := prover.analyzer.conditionOf(declaration.Type)
	if symbol == nil || condition == nil || condition.DefinitionError != nil {
		return
	}

	prover.obligateDefault(declaration, condition, name.Text())

	if declaration.QuestionToken != nil {
		return
	}

	term := prover.freshVariable(sortOfPrimitive(condition.Primitive))
	if condition.Predicate != nil {
		prover.hypotheses = append(prover.hypotheses, smt.ApplyPredicate(condition.Predicate, term))
		prover.hypothesisText = append(prover.hypothesisText, name.Text()+": "+condition.Label())
		prover.declared[symbol] = condition
	}

	prover.observe = append(prover.observe, smt.Observed{Label: name.Text(), Term: term})
	prover.state[symbol] = scalarValue(term)
}

// obligateDefault records the obligation of the default value of a parameter.
func (prover *prover) obligateDefault(declaration *shimast.ParameterDeclaration, condition *Contract, name string) {
	if declaration.Initializer == nil {
		return
	}

	initial := prover.value(declaration.Initializer)
	if initial.scalar {
		prover.obligate(
			declaration.Initializer,
			condition,
			initial.term,
			"default value of parameter "+name,
			"defaults to",
		)
	}
}

func (prover *prover) symbolOf(identifier *shimast.Node) *shimast.Symbol {
	return prover.analyzer.checker.GetSymbolAtLocation(identifier)
}

// obligate records that term must satisfy condition. Bare primitive types
// have nothing to prove: TypeScript already guarantees the typeof.
func (prover *prover) obligate(
	node *shimast.Node,
	condition *Contract,
	term smt.Term,
	what, shows string,
	extraPath ...smt.Term,
) {
	if condition == nil || condition.Predicate == nil || term.Sort != sortOfPrimitive(condition.Primitive) {
		return
	}

	path := slices.Concat(prover.path, extraPath)
	prover.obligations = append(
		prover.obligations,
		obligation{node: node, what: what, shows: shows, condition: condition, path: path, term: term},
	)
}

func (prover *prover) returnValue(expression *shimast.Node) {
	result := prover.value(expression)
	if prover.returnCondition != nil && result.scalar {
		prover.obligate(expression, prover.returnCondition, result.term, "return value", "returns")
	}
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

// mergeValue joins the values of a binding in the two branches of a condition.
func mergeValue(condition smt.Term, left, right value) value {
	if left.array != nil && left.array == right.array {
		return left
	}

	if !left.scalar || !right.scalar || left.term.Sort != right.term.Sort {
		return unknownValue()
	}

	if left.term.Text == right.term.Text {
		return left
	}

	return scalarValue(smt.IfThenElse(condition, left.term, right.term))
}

// havoc forgets the value of every binding assigned anywhere in node: the
// code there may run any number of times, or stop at any point. The bindings
// are visited in the order they are declared, not in the random order of Go
// map iteration, so the new constants get the same names on every run.
func (prover *prover) havoc(node *shimast.Node, why string) {
	assigned := assignedNames(node)

	for _, symbol := range inDeclarationOrder(prover.state) {
		current := prover.state[symbol]
		if !assigned[symbol.Name()] {
			continue
		}

		if current.scalar {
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
		shimast.KindForOfStatement: func(statement *shimast.Node) bool {
			prover.executeForOf(statement)

			return false
		},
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

// executeForOf runs the body once for an arbitrary element. Bindings the loop
// assigns are unknown in the body and after the loop.
func (prover *prover) executeForOf(statement *shimast.Node) {
	loop := statement.AsForInOrOfStatement()
	iterable := prover.value(loop.Expression)
	prover.havoc(statement, "assigned in a loop")
	before, path := copyState(prover.state), prover.path

	name := loopVariable(loop.Initializer)
	if name == nil {
		prover.value(loop.Initializer)
	} else {
		element, extra := prover.elementOf(iterable, name, "element of "+nodeText(prover.file, loop.Expression))

		prover.path = append(appendTerm(path), extra...)
		if symbol := prover.symbolOf(name); symbol != nil {
			prover.state[symbol] = element
		}
	}

	prover.executeStatement(loop.Statement)
	prover.state, prover.path = before, path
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

// anyElement is an arbitrary element of a tracked array, with the hypotheses
// that hold for it; for anything else it is an unanalysed value.
func (prover *prover) anyElement(iterable value, sort smt.Sort, what string) (value, []smt.Term) {
	if iterable.array != nil && iterable.array.element != nil {
		element := prover.freshVariable(sort)

		return scalarValue(element), iterable.array.element(element)
	}

	return prover.opaqueValue(sort, what), nil
}

// elementOf is anyElement for an element whose type is the type of node.
func (prover *prover) elementOf(iterable value, node *shimast.Node, what string) (value, []smt.Term) {
	sort, found := prover.analyzer.sortOfType(node)
	if !found {
		return unknownValue(), nil
	}

	return prover.anyElement(iterable, sort, what)
}

// executeUnknown handles every other statement (loops, switch, labels): the
// bindings it assigns become unknown first, then its parts are executed for
// their obligations, each from that state and without the guards of the
// statement itself; afterwards the state is the same unknown state.
func (prover *prover) executeUnknown(statement *shimast.Node) {
	prover.declareLoopInitializer(statement)
	prover.havoc(statement, "assigned in a loop or another statement the prover does not analyse")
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
		prover.bindPattern(name)

		return
	}

	symbol := prover.symbolOf(name)
	if symbol == nil {
		return
	}

	if variable.Type != nil {
		prover.obligateDeclared(variable, symbol, name.Text(), initial)
	}

	if initial.array != nil && (!isConstantDeclaration(declaration) || prover.unstableArrays[name.Text()]) {
		initial = unknownValue()
	}

	prover.state[symbol] = initial
}

// obligateDeclared records the obligations of a variable declared with a
// contract type, or with an array type of a contract: its initial value, or
// every element of its initial array.
func (prover *prover) obligateDeclared(
	variable *shimast.VariableDeclaration,
	symbol *shimast.Symbol,
	name string,
	initial value,
) {
	if condition := prover.analyzer.conditionOf(variable.Type); condition != nil && condition.Predicate != nil {
		prover.declared[symbol] = condition
		if initial.scalar {
			prover.obligate(
				variable.Initializer,
				condition,
				initial.term,
				"initial value of variable "+name,
				"stores "+name+" =",
			)
		}
	}

	element := prover.analyzer.elementContractOf(variable.Type)
	if element == nil || variable.Initializer == nil {
		return
	}

	term, extra := prover.anyElement(initial, sortOfPrimitive(element.Primitive), "element of "+name)
	if term.scalar {
		prover.obligate(
			variable.Initializer,
			element,
			term.term,
			"elements of variable "+name,
			"contains element =",
			extra...)
	}
}

// bindPattern binds every name of a destructuring pattern to an unanalysed
// value, read once.
func (prover *prover) bindPattern(pattern *shimast.Node) {
	if pattern.Kind == shimast.KindBindingElement {
		if name := pattern.Name(); name != nil && name.Kind == shimast.KindIdentifier {
			prover.bindDestructured(name)

			return
		}
	}

	pattern.ForEachChild(func(child *shimast.Node) bool {
		prover.bindPattern(child)

		return false
	})
}

// bindDestructured binds a name of a destructuring pattern.
func (prover *prover) bindDestructured(name *shimast.Node) {
	if symbol := prover.symbolOf(name); symbol != nil {
		prover.state[symbol] = prover.opaqueOf(name, name.Text()+" (destructured)")
	}
}

func appendTerm(path []smt.Term, terms ...smt.Term) []smt.Term {
	extended := make([]smt.Term, len(path), len(path)+len(terms))
	copy(extended, path)

	return append(extended, terms...)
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
	if result.scalar && result.term.Sort == smt.Boolean {
		return result.term
	}

	return prover.opaqueValue(smt.Boolean, "truthiness of "+nodeText(prover.file, node)).term
}

// value evaluates an expression: its obligations are recorded, its effects on
// local bindings are applied, and its value is returned.
func (prover *prover) value(node *shimast.Node) value {
	node = skipOuter(node)
	if evaluate, found := prover.expressions[node.Kind]; found {
		return evaluate(node)
	}

	prover.walk(node)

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
		shimast.KindArrowFunction:            ownFunction,
		shimast.KindFunctionExpression:       ownFunction,
		shimast.KindClassExpression:          ownFunction,
	}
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
	name := identifier.Text()

	symbol := prover.symbolOf(identifier)
	if prover.volatile[name] {
		return prover.opaqueOf(identifier, name+" (assigned in a nested function)")
	}

	if current, found := prover.state[symbol]; found && symbol != nil {
		return current
	}

	if global, found := prover.globalNumber(identifier); found {
		return global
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

	if operand.scalar {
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

	if old.scalar && old.term.Sort == smt.Float {
		operation := addition
		if operator == shimast.KindMinusMinusToken {
			operation = subtraction
		}

		updated = scalarValue(smt.Arithmetic(operation, old.term, smt.Number(incrementStep)))
	}

	prover.assign(target, updated)

	return updated
}

// assign stores a value in an assignment target. A binding declared with a
// contract type gets an obligation for the stored value.
func (prover *prover) assign(target *shimast.Node, stored value) {
	target = skipOuter(target)
	if target.Kind != shimast.KindIdentifier {
		prover.evaluateAssignedObject(target)

		return
	}

	symbol := prover.symbolOf(target)
	if symbol == nil {
		return
	}

	if condition := prover.declared[symbol]; condition != nil && stored.scalar {
		prover.obligate(
			target.Parent,
			condition,
			stored.term,
			"value assigned to "+target.Text(),
			"stores "+target.Text()+" =",
		)
	}

	if _, local := prover.state[symbol]; local {
		if stored.array != nil {
			stored = unknownValue()
		}

		prover.state[symbol] = stored
	}
}

// evaluateAssignedObject evaluates the object of a property or element that
// is assigned, and the index of the element, for their obligations and
// effects. Properties and elements are not tracked.
func (prover *prover) evaluateAssignedObject(target *shimast.Node) {
	if target.Kind != shimast.KindPropertyAccessExpression && target.Kind != shimast.KindElementAccessExpression {
		return
	}

	prover.value(target.Expression())

	if target.Kind == shimast.KindElementAccessExpression {
		prover.value(target.AsElementAccessExpression().ArgumentExpression)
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
	if left.scalar && right.scalar {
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
	if !left.scalar || !right.scalar {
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

	if left.scalar && left.term.Sort == smt.Boolean {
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
	if !left.scalar || left.term.Sort != smt.Boolean || !right.scalar || right.term.Sort != smt.Boolean {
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
	if whenTrue.scalar && whenFalse.scalar && whenTrue.term.Sort == whenFalse.term.Sort {
		return scalarValue(smt.IfThenElse(condition, whenTrue.term, whenFalse.term))
	}

	return prover.opaqueOf(node, nodeText(prover.file, node))
}

func (prover *prover) propertyAccess(node *shimast.Node) value {
	access := node.AsPropertyAccessExpression()

	object := prover.value(access.Expression)
	if access.Name() != nil && access.Name().Text() == "length" && access.QuestionDotToken == nil {
		if object.scalar && object.term.Sort == smt.String {
			return scalarValue(smt.Length(object.term))
		}

		if object.array != nil {
			return scalarValue(smt.Number(float64(object.array.length)))
		}
	}

	return prover.opaqueOf(node, nodeText(prover.file, node))
}

// elementAccess reads values[index]. For a tracked array and a literal index below
// its length, the element carries the facts of the array.
func (prover *prover) elementAccess(node *shimast.Node) value {
	access := node.AsElementAccessExpression()
	object := prover.value(access.Expression)

	index := skipOuter(access.ArgumentExpression)
	if object.array != nil && access.QuestionDotToken == nil && index.Kind == shimast.KindNumericLiteral {
		position, elementAccessError := parseNumericLiteral(index.Text())
		if elementAccessError == nil && position == math.Trunc(position) && position >= firstElement &&
			int(position) < object.array.length {
			element, extra := prover.elementOf(object, node, nodeText(prover.file, node))
			prover.hypotheses = append(prover.hypotheses, extra...)

			return element
		}
	}

	prover.value(access.ArgumentExpression)

	return prover.opaqueOf(node, nodeText(prover.file, node)+" (index not proven in bounds)")
}

// arrayLiteral tracks [a, b, ...]: every element is one of the listed values.
func (prover *prover) arrayLiteral(node *shimast.Node) value {
	elements := node.AsArrayLiteralExpression().Elements.Nodes
	terms := make([]smt.Term, emptyLength, len(elements))
	tracked := true

	for _, element := range elements {
		current := prover.value(element)
		if element.Kind == shimast.KindSpreadElement || element.Kind == shimast.KindOmittedExpression ||
			!current.scalar || !sameSort(terms, current.term) {
			tracked = false

			continue
		}

		terms = append(terms, current.term)
	}

	if !tracked {
		return untrackedArray()
	}

	return arrayValue(&arrayFacts{length: len(terms), element: oneOf(terms)})
}

// sameSort reports whether term has the sort of the terms before it.
func sameSort(terms []smt.Term, term smt.Term) bool {
	return len(terms) == emptyLength || terms[firstElement].Sort == term.Sort
}

// oneOf is the fact that an element is one of terms.
func oneOf(terms []smt.Term) func(element smt.Term) []smt.Term {
	return func(element smt.Term) []smt.Term {
		options := make([]smt.Term, emptyLength, len(terms))
		for _, term := range terms {
			options = append(options, smt.Equal(element, term))
		}

		return []smt.Term{smt.Or(options...)}
	}
}
