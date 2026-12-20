package analyze

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/ts-contracts/plugin/smt"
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
// for any element w; it is nil when nothing is known about the elements.
type arrayFacts struct {
	element func(element smt.Term) []smt.Term
	length  int
}

func scalarValue(term smt.Term) value { return value{term: term, scalar: true} }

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
	state           map[*shimast.Symbol]value
	file            *shimast.SourceFile
	returnCondition *Contract
	analyzer        *Analyzer
	unstableArrays  map[string]bool
	volatile        map[string]bool
	outerConstants  map[*shimast.Symbol]value
	declared        map[*shimast.Symbol]*Contract
	name            string
	declarations    []smt.Declaration
	obligations     []obligation
	opaque          []opaqueValue
	observe         []smt.Observed
	hypothesisText  []string
	hypotheses      []smt.Term
	path            []smt.Term
	fresh           int
}

func (analyzer *Analyzer) newProver(file *shimast.SourceFile, name string, scope *shimast.Node) *prover {
	volatile, unstable := scanScope(scope)

	return &prover{
		analyzer: analyzer, file: file, name: name,
		state: map[*shimast.Symbol]value{}, declared: map[*shimast.Symbol]*Contract{},
		outerConstants: map[*shimast.Symbol]value{}, volatile: volatile, unstableArrays: unstable,
	}
}

func (prover *prover) freshVariable(prefix string, sort smt.Sort) smt.Term {
	prover.fresh++
	name := fmt.Sprintf("|%s#%d|", strings.ReplaceAll(prefix, "|", ""), prover.fresh)
	prover.declarations = append(prover.declarations, smt.Declaration{Name: name, Sort: sort})

	return smt.Variable(name, sort)
}

// opaqueOf returns an unanalysed value of the TypeScript type of node.
func (prover *prover) opaqueOf(node *shimast.Node, what string) value {
	sort, found := prover.analyzer.sortOfType(node)
	if !found {
		return value{}
	}

	return prover.opaqueValue(sort, what)
}

func (prover *prover) opaqueValue(sort smt.Sort, what string) value {
	term := prover.freshVariable("opaque", sort)
	prover.opaque = append(prover.opaque, opaqueValue{name: term.Text, what: what})

	return scalarValue(term)
}

// sortOfType maps the TypeScript type of an expression to an SMT sort.
func (analyzer *Analyzer) sortOfType(node *shimast.Node) (smt.Sort, bool) {
	typeAtNode := analyzer.checker.GetTypeAtLocation(node)
	if typeAtNode == nil {
		return 0, false
	}

	flags := typeAtNode.Flags()
	switch {
	case flags&shimchecker.TypeFlagsNumberLike != 0:
		return smt.Float, true
	case flags&shimchecker.TypeFlagsStringLike != 0:
		return smt.String, true
	case flags&shimchecker.TypeFlagsBooleanLike != 0:
		return smt.Boolean, true
	}

	return 0, false
}

func sortOfPrimitive(primitive string) smt.Sort {
	switch primitive {
	case "string":
		return smt.String
	case "boolean":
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
	if body.Kind == shimast.KindBlock {
		prover.executeStatements(body.AsBlock().Statements.Nodes)
	} else if returnCondition != nil {
		prover.returnValue(body)
	} else {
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

	if declaration.Initializer != nil {
		initial := prover.value(declaration.Initializer)
		if initial.scalar {
			prover.obligate(
				declaration.Initializer,
				condition,
				initial.term,
				"default value of parameter "+name.Text(),
				"defaults to",
			)
		}
	}

	if declaration.QuestionToken != nil {
		return
	}

	term := prover.freshVariable("parameter:"+name.Text(), sortOfPrimitive(condition.Primitive))
	if condition.Predicate != nil {
		prover.hypotheses = append(prover.hypotheses, smt.ApplyPredicate(condition.Predicate, term))
		prover.hypothesisText = append(prover.hypothesisText, name.Text()+": "+condition.Label())
		prover.declared[symbol] = condition
	}

	prover.observe = append(prover.observe, smt.Observed{Label: name.Text(), Term: term})
	prover.state[symbol] = scalarValue(term)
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

	path := append(append([]smt.Term{}, prover.path...), extraPath...)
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
	out := make(map[*shimast.Symbol]value, len(state))
	maps.Copy(out, state)

	return out
}

// mergeState joins the states of the two branches of a condition.
func mergeState(condition smt.Term, whenTrue, whenFalse map[*shimast.Symbol]value) map[*shimast.Symbol]value {
	out := map[*shimast.Symbol]value{}

	for symbol, left := range whenTrue {
		right, found := whenFalse[symbol]
		if !found {
			continue
		}

		switch {
		case left.scalar && right.scalar && left.term.Sort == right.term.Sort:
			if left.term.Text == right.term.Text {
				out[symbol] = left
			} else {
				out[symbol] = scalarValue(smt.IfThenElse(condition, left.term, right.term))
			}
		case left.array != nil && left.array == right.array:
			out[symbol] = left
		default:
			out[symbol] = value{}
		}
	}

	return out
}

// havoc forgets the value of every binding assigned anywhere in node: the
// code there may run any number of times, or stop at any point.
func (prover *prover) havoc(node *shimast.Node, why string) {
	assigned := assignedNames(node)
	for symbol, current := range prover.state {
		if !assigned[symbol.Name()] {
			continue
		}

		if current.scalar {
			prover.state[symbol] = prover.opaqueValue(current.term.Sort, symbol.Name()+" ("+why+")")
		} else {
			prover.state[symbol] = value{}
		}
	}
}

// executeStatements runs statements in order and reports whether every path
// through them stopped (return, throw, break or continue).
func (prover *prover) executeStatements(statements []*shimast.Node) bool {
	return slices.ContainsFunc(statements, prover.executeStatement)
}

func (prover *prover) executeStatement(statement *shimast.Node) bool {
	switch statement.Kind {
	case shimast.KindEmptyStatement, shimast.KindFunctionDeclaration, shimast.KindClassDeclaration,
		shimast.KindInterfaceDeclaration, shimast.KindTypeAliasDeclaration, shimast.KindImportDeclaration,
		shimast.KindImportEqualsDeclaration, shimast.KindDebuggerStatement:
		return false
	case shimast.KindReturnStatement:
		if expression := statement.AsReturnStatement().Expression; expression != nil {
			prover.returnValue(expression)
		}

		return true
	case shimast.KindThrowStatement:
		prover.value(statement.AsThrowStatement().Expression)

		return true
	case shimast.KindBreakStatement, shimast.KindContinueStatement:
		return true
	case shimast.KindBlock:
		return prover.executeStatements(statement.AsBlock().Statements.Nodes)
	case shimast.KindIfStatement:
		return prover.executeIf(statement.AsIfStatement())
	case shimast.KindVariableStatement:
		prover.declare(statement.AsVariableStatement().DeclarationList)

		return false
	case shimast.KindExpressionStatement:
		prover.value(statement.AsExpressionStatement().Expression)

		return false
	case shimast.KindTryStatement:
		return prover.executeTry(statement.AsTryStatement())
	case shimast.KindForOfStatement:
		prover.executeForOf(statement)

		return false
	}

	prover.executeUnknown(statement)

	return false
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
	tryState := prover.state
	stopped := tryStopped

	if statement.CatchClause != nil {
		prover.state, prover.path = copyState(before), path
		prover.havoc(statement.TryBlock, "assigned in a try block")
		catchStopped := prover.executeStatements(statement.CatchClause.AsCatchClause().Block.AsBlock().Statements.Nodes)
		catchState := prover.state

		switch {
		case tryStopped && catchStopped:
			stopped = true
		case tryStopped:
			prover.state = catchState
		case catchStopped:
			prover.state = tryState
		default:
			threw := prover.opaqueValue(smt.Boolean, "whether the try block threw")
			prover.state = mergeState(threw.term, catchState, tryState)
		}

		stopped = tryStopped && catchStopped
	}

	prover.path = path
	if statement.FinallyBlock != nil {
		after := prover.state
		prover.state = copyState(before)
		prover.havoc(statement.AsNode(), "assigned in a try statement")

		if prover.executeStatements(statement.FinallyBlock.AsBlock().Statements.Nodes) {
			return true
		}

		prover.state = after
		prover.havoc(statement.FinallyBlock, "assigned in a finally block")
	}

	return stopped
}

// executeForOf runs the body once for an arbitrary element. Bindings the loop
// assigns are unknown in the body and after the loop.
func (prover *prover) executeForOf(statement *shimast.Node) {
	loop := statement.AsForInOrOfStatement()
	iterable := prover.value(loop.Expression)
	prover.havoc(statement, "assigned in a loop")
	before, path := copyState(prover.state), prover.path

	initializer := loop.Initializer
	if initializer.Kind == shimast.KindVariableDeclarationList {
		declarations := initializer.AsVariableDeclarationList().Declarations.Nodes
		if len(declarations) == 1 && declarations[0].Name().Kind == shimast.KindIdentifier {
			name := declarations[0].Name()
			element, extra := prover.elementOf(iterable, name, "element of "+nodeText(prover.file, loop.Expression))

			prover.path = append(appendTerm(path), extra...)
			if symbol := prover.symbolOf(name); symbol != nil {
				prover.state[symbol] = element
			}
		} else {
			prover.value(initializer)
		}
	} else {
		prover.value(initializer)
	}

	prover.executeStatement(loop.Statement)
	prover.state, prover.path = before, path
}

// anyElement is an arbitrary element of a tracked array, with the hypotheses
// that hold for it; for anything else it is an unanalysed value.
func (prover *prover) anyElement(iterable value, sort smt.Sort, what string) (value, []smt.Term) {
	if iterable.array != nil && iterable.array.element != nil {
		element := prover.freshVariable("element", sort)

		return scalarValue(element), iterable.array.element(element)
	}

	return prover.opaqueValue(sort, what), nil
}

// elementOf is anyElement for an element whose type is the type of node.
func (prover *prover) elementOf(iterable value, node *shimast.Node, what string) (value, []smt.Term) {
	sort, found := prover.analyzer.sortOfType(node)
	if !found {
		return value{}, nil
	}

	return prover.anyElement(iterable, sort, what)
}

// executeUnknown handles every other statement (loops, switch, labels): the
// bindings it assigns become unknown first, then its parts are executed for
// their obligations, each from that state and without the guards of the
// statement itself; afterwards the state is the same unknown state.
func (prover *prover) executeUnknown(statement *shimast.Node) {
	if statement.Kind == shimast.KindForStatement {
		if initializer := statement.AsForStatement().Initializer; initializer != nil &&
			initializer.Kind == shimast.KindVariableDeclarationList {
			prover.declare(initializer)
		}
	}

	prover.havoc(statement, "assigned in a loop or another statement the prover does not analyse")
	before, path := copyState(prover.state), prover.path

	statement.ForEachChild(func(child *shimast.Node) bool {
		prover.state, prover.path = copyState(before), path

		switch {
		case child.Kind == shimast.KindVariableDeclarationList:
		case child.Kind == shimast.KindCaseBlock:
			for _, clause := range child.AsCaseBlock().Clauses.Nodes {
				prover.state, prover.path = copyState(before), path

				clause.ForEachChild(func(part *shimast.Node) bool {
					if isStatement(part) {
						prover.executeStatement(part)
					} else {
						prover.value(part)
					}

					return false
				})
			}
		case isStatement(child):
			prover.executeStatement(child)
		default:
			prover.value(child)
		}

		return false
	})

	prover.state, prover.path = before, path
}

// declare binds the variables of a declaration list. A variable whose type
// is a contract gets an obligation for its initial value.
func (prover *prover) declare(list *shimast.Node) {
	constant := list.Flags&shimast.NodeFlagsConst != 0
	for _, declaration := range list.AsVariableDeclarationList().Declarations.Nodes {
		variable := declaration.AsVariableDeclaration()

		initial := value{}
		if variable.Initializer != nil {
			initial = prover.value(variable.Initializer)
		}

		name := declaration.Name()
		if name.Kind != shimast.KindIdentifier {
			prover.bindPattern(name)

			continue
		}

		symbol := prover.symbolOf(name)
		if symbol == nil {
			continue
		}

		if variable.Type != nil {
			if condition := prover.analyzer.conditionOf(variable.Type); condition != nil && condition.Predicate != nil {
				prover.declared[symbol] = condition
				if initial.scalar {
					prover.obligate(
						variable.Initializer,
						condition,
						initial.term,
						"initial value of variable "+name.Text(),
						"stores "+name.Text()+" =",
					)
				}
			}

			if element := prover.analyzer.elementContractOf(
				variable.Type,
			); element != nil &&
				variable.Initializer != nil {
				term, extra := prover.anyElement(initial, sortOfPrimitive(element.Primitive), "element of "+name.Text())
				if term.scalar {
					prover.obligate(
						variable.Initializer,
						element,
						term.term,
						"elements of variable "+name.Text(),
						"contains element =",
						extra...)
				}
			}
		}

		if initial.array != nil && (!constant || prover.unstableArrays[name.Text()]) {
			initial = value{}
		}

		prover.state[symbol] = initial
	}
}

// bindPattern binds every name of a destructuring pattern to an unanalysed
// value, read once.
func (prover *prover) bindPattern(pattern *shimast.Node) {
	var visit func(node *shimast.Node)

	visit = func(node *shimast.Node) {
		if node.Kind == shimast.KindBindingElement {
			if name := node.Name(); name != nil && name.Kind == shimast.KindIdentifier {
				if symbol := prover.symbolOf(name); symbol != nil {
					prover.state[symbol] = prover.opaqueOf(name, name.Text()+" (destructured)")
				}

				return
			}
		}

		node.ForEachChild(func(child *shimast.Node) bool {
			visit(child)

			return false
		})
	}
	visit(pattern)
}

func appendTerm(path []smt.Term, terms ...smt.Term) []smt.Term {
	out := make([]smt.Term, len(path), len(path)+len(terms))
	copy(out, path)

	return append(out, terms...)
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
	switch node.Kind {
	case shimast.KindNumericLiteral:
		number, valueError := parseNumericLiteral(node.Text())
		if valueError != nil {
			return prover.opaqueOf(node, nodeText(prover.file, node))
		}

		return scalarValue(smt.Number(number))
	case shimast.KindStringLiteral, shimast.KindNoSubstitutionTemplateLiteral:
		return scalarValue(smt.StringLiteral(node.Text()))
	case shimast.KindTrueKeyword:
		return scalarValue(smt.BooleanLiteral(true))
	case shimast.KindFalseKeyword:
		return scalarValue(smt.BooleanLiteral(false))
	case shimast.KindIdentifier:
		return prover.read(node)
	case shimast.KindPrefixUnaryExpression:
		return prover.prefixUnary(node)
	case shimast.KindPostfixUnaryExpression:
		unary := node.AsPostfixUnaryExpression()
		old := prover.value(unary.Operand)
		prover.increment(unary.Operand, unary.Operator, old)

		return old
	case shimast.KindBinaryExpression:
		return prover.binary(node)
	case shimast.KindConditionalExpression:
		return prover.conditional(node)
	case shimast.KindPropertyAccessExpression:
		return prover.propertyAccess(node)
	case shimast.KindElementAccessExpression:
		return prover.elementAccess(node)
	case shimast.KindCallExpression, shimast.KindNewExpression:
		return prover.call(node)
	case shimast.KindArrayLiteralExpression:
		return prover.arrayLiteral(node)
	case shimast.KindArrowFunction, shimast.KindFunctionExpression, shimast.KindClassExpression:
		// Analysed as functions of their own.
		return value{}
	}

	prover.walk(node)

	return prover.opaqueOf(node, nodeText(prover.file, node))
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

	if prover.analyzer.isGlobalLibrary(identifier) {
		switch name {
		case "NaN":
			return scalarValue(smt.Number(math.NaN()))
		case "Infinity":
			return scalarValue(smt.Number(math.Inf(1)))
		}
	}

	if symbol != nil && isConstant(symbol) {
		if cached, found := prover.outerConstants[symbol]; found {
			return cached
		}

		cached := prover.opaqueOf(identifier, name+" (declared outside this function)")
		prover.outerConstants[symbol] = cached

		return cached
	}

	return prover.opaqueOf(identifier, name+" (declared outside this function)")
}

func isConstant(symbol *shimast.Symbol) bool {
	declaration := symbol.ValueDeclaration()
	if declaration == nil || declaration.Kind != shimast.KindVariableDeclaration || declaration.Parent == nil {
		return false
	}

	return declaration.Parent.Flags&shimast.NodeFlagsConst != 0
}

func (prover *prover) prefixUnary(node *shimast.Node) value {
	unary := node.AsPrefixUnaryExpression()

	operand := prover.value(unary.Operand)
	switch {
	case unary.Operator == shimast.KindPlusPlusToken || unary.Operator == shimast.KindMinusMinusToken:
		return prover.increment(unary.Operand, unary.Operator, operand)
	case !operand.scalar:
	case unary.Operator == shimast.KindMinusToken && operand.term.Sort == smt.Float:
		return scalarValue(smt.Negate(operand.term))
	case unary.Operator == shimast.KindPlusToken && operand.term.Sort == smt.Float:
		return operand
	case unary.Operator == shimast.KindExclamationToken && operand.term.Sort == smt.Boolean:
		return scalarValue(smt.Not(operand.term))
	}

	return prover.opaqueOf(node, nodeText(prover.file, node))
}

// increment applies ++ or -- to target and returns the new value.
func (prover *prover) increment(target *shimast.Node, operator shimast.Kind, old value) value {
	updated := value{}

	if old.scalar && old.term.Sort == smt.Float {
		operation := "+"
		if operator == shimast.KindMinusMinusToken {
			operation = "-"
		}

		updated = scalarValue(smt.Arithmetic(operation, old.term, smt.Number(1)))
	}

	prover.assign(target, updated)

	return updated
}

// assign stores a value in an assignment target. A binding declared with a
// contract type gets an obligation for the stored value.
func (prover *prover) assign(target *shimast.Node, stored value) {
	target = skipOuter(target)
	if target.Kind != shimast.KindIdentifier {
		// Properties and elements are not tracked. Their object is evaluated
		// for its obligations and effects.
		if target.Kind == shimast.KindPropertyAccessExpression || target.Kind == shimast.KindElementAccessExpression {
			prover.value(target.Expression())

			if target.Kind == shimast.KindElementAccessExpression {
				prover.value(target.AsElementAccessExpression().ArgumentExpression)
			}
		}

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
			stored = value{}
		}

		prover.state[symbol] = stored
	}
}

var compoundOperators = map[shimast.Kind]string{
	shimast.KindPlusEqualsToken: "+", shimast.KindMinusEqualsToken: "-",
	shimast.KindAsteriskEqualsToken: "*", shimast.KindSlashEqualsToken: "/",
}

func (prover *prover) binary(node *shimast.Node) value {
	expression := node.AsBinaryExpression()

	operator := expression.OperatorToken.Kind
	switch operator {
	case shimast.KindEqualsToken:
		stored := prover.value(expression.Right)
		prover.assign(expression.Left, stored)

		return stored
	case shimast.KindCommaToken:
		prover.value(expression.Left)

		return prover.value(expression.Right)
	case shimast.KindAmpersandAmpersandToken, shimast.KindBarBarToken:
		return prover.logical(node)
	}

	if arithmetic, compound := compoundOperators[operator]; compound {
		left := prover.value(expression.Left)
		right := prover.value(expression.Right)

		stored := value{}
		if left.scalar && right.scalar {
			stored = prover.arithmetic(node, arithmetic, left.term, right.term)
		}

		prover.assign(expression.Left, stored)

		return stored
	}

	if isAssignmentOperator(operator) {
		prover.value(expression.Right)
		prover.assign(expression.Left, value{})

		return prover.opaqueOf(node, nodeText(prover.file, node))
	}

	left := prover.value(expression.Left)

	right := prover.value(expression.Right)
	if !left.scalar || !right.scalar {
		return prover.opaqueOf(node, nodeText(prover.file, node))
	}

	switch operator {
	case shimast.KindPlusToken:
		return prover.arithmetic(node, "+", left.term, right.term)
	case shimast.KindMinusToken:
		return prover.arithmetic(node, "-", left.term, right.term)
	case shimast.KindAsteriskToken:
		return prover.arithmetic(node, "*", left.term, right.term)
	case shimast.KindSlashToken:
		return prover.arithmetic(node, "/", left.term, right.term)
	case shimast.KindLessThanToken,
		shimast.KindLessThanEqualsToken,
		shimast.KindGreaterThanToken,
		shimast.KindGreaterThanEqualsToken:
		if left.term.Sort == smt.Float && right.term.Sort == smt.Float {
			relation := map[shimast.Kind]string{shimast.KindLessThanToken: "<", shimast.KindLessThanEqualsToken: "<=", shimast.KindGreaterThanToken: ">", shimast.KindGreaterThanEqualsToken: ">="}[operator]

			return scalarValue(smt.Compare(relation, left.term, right.term))
		}
	case shimast.KindEqualsEqualsEqualsToken, shimast.KindExclamationEqualsEqualsToken:
		if left.term.Sort == right.term.Sort {
			equal := smt.Equal(left.term, right.term)
			if left.term.Sort == smt.Float {
				equal = smt.Compare("===", left.term, right.term)
			}

			if operator == shimast.KindExclamationEqualsEqualsToken {
				return scalarValue(smt.Not(equal))
			}

			return scalarValue(equal)
		}
		// Values of different types are never strictly equal.
		return scalarValue(smt.BooleanLiteral(operator == shimast.KindExclamationEqualsEqualsToken))
	}

	return prover.opaqueOf(node, nodeText(prover.file, node))
}

// arithmetic encodes + - * / on two numbers, and + on two strings.
func (prover *prover) arithmetic(node *shimast.Node, operation string, left, right smt.Term) value {
	switch {
	case left.Sort == smt.Float && right.Sort == smt.Float:
		return scalarValue(smt.Arithmetic(operation, left, right))
	case operation == "+" && left.Sort == smt.String && right.Sort == smt.String:
		return scalarValue(smt.Concat(left, right))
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

// elementAccess reads xs[i]. For a tracked array and a literal index below
// its length, the element carries the facts of the array.
func (prover *prover) elementAccess(node *shimast.Node) value {
	access := node.AsElementAccessExpression()
	object := prover.value(access.Expression)

	index := skipOuter(access.ArgumentExpression)
	if object.array != nil && access.QuestionDotToken == nil && index.Kind == shimast.KindNumericLiteral {
		position, elementAccessError := parseNumericLiteral(index.Text())
		if elementAccessError == nil && position == math.Trunc(position) && position >= 0 &&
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
	terms := make([]smt.Term, 0, len(elements))
	tracked := true

	for _, element := range elements {
		current := prover.value(element)
		if element.Kind == shimast.KindSpreadElement || element.Kind == shimast.KindOmittedExpression ||
			!current.scalar ||
			(len(terms) > 0 && terms[0].Sort != current.term.Sort) {
			tracked = false

			continue
		}

		terms = append(terms, current.term)
	}

	if !tracked {
		return value{array: &arrayFacts{length: -1}}
	}

	return value{array: &arrayFacts{length: len(terms), element: func(element smt.Term) []smt.Term {
		options := make([]smt.Term, 0, len(terms))
		for _, term := range terms {
			options = append(options, smt.Equal(element, term))
		}

		return []smt.Term{smt.Or(options...)}
	}}}
}
