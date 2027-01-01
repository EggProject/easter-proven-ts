package analyze

import (
	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/diagnostic"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// executeStatements runs statements in order and reports whether every path
// through them stopped (return, throw, break or continue).
func (prover *prover) executeStatements(statements []*shimast.Node) bool {
	for index, statement := range statements {
		if prover.executeStatement(statement) {
			prover.skip(statements[index+singleArgument:])

			return true
		}
	}

	return false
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
		shimast.KindEmptyStatement:      noEffect,
		shimast.KindFunctionDeclaration: noEffect,
		shimast.KindClassDeclaration: func(statement *shimast.Node) bool {
			prover.evaluatedClass(statement)

			return false
		},
		shimast.KindInterfaceDeclaration:    noEffect,
		shimast.KindTypeAliasDeclaration:    noEffect,
		shimast.KindImportDeclaration:       noEffect,
		shimast.KindImportEqualsDeclaration: noEffect,
		shimast.KindDebuggerStatement:       noEffect,
		shimast.KindModuleDeclaration:       prover.executeNamespace,
		shimast.KindBreakStatement:          stops,
		shimast.KindContinueStatement:       prover.executeContinue,
		shimast.KindLabeledStatement:        prover.executeLabeled,
		shimast.KindForInStatement:          prover.executeForIn,
		shimast.KindReturnStatement: func(statement *shimast.Node) bool {
			if expression := statement.AsReturnStatement().Expression; expression != nil {
				prover.returnValue(expression)
			} else {
				prover.obligatePromise(statement, unknownValue())
			}

			prover.obligateBorrowedAtExit(statement)

			return true
		},
		shimast.KindThrowStatement: prover.executeThrow,
		shimast.KindBlock:          prover.executeBlock,
		shimast.KindIfStatement: func(statement *shimast.Node) bool {
			return prover.executeIf(statement.AsIfStatement())
		},
		shimast.KindVariableStatement: func(statement *shimast.Node) bool {
			prover.declare(statement.AsVariableStatement().DeclarationList)
			prover.recordPatterns(statement.AsVariableStatement().DeclarationList)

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

// executeThrow executes a throw statement: what it throws has to be an Error.
func (prover *prover) executeThrow(statement *shimast.Node) bool {
	thrown := statement.AsThrowStatement().Expression
	prover.obligateError(thrown, prover.value(thrown), "thrown value", "throws")
	prover.obligateBorrowedAt(statement, diagnostic.WhenItThrows)

	return true
}

// executeBlock executes the statements of a block, and what its using
// declarations run at its end.
func (prover *prover) executeBlock(block *shimast.Node) bool {
	statements := block.AsBlock().Statements.Nodes
	stopped := prover.executeStatements(statements)
	prover.dispose(statements)

	return stopped
}

// executeNamespace executes the statements of a namespace, which run once, where it is
// written. One that only says what other code has, declare global, runs nothing.
func (prover *prover) executeNamespace(namespace *shimast.Node) bool {
	body := namespace.AsModuleDeclaration().Body

	switch {
	case body == nil || isAmbient(namespace):
		return false
	case body.Kind == shimast.KindModuleDeclaration:
		// namespace Shop.Prices
		return prover.executeNamespace(body)
	default:
		return prover.executeStatements(body.AsModuleBlock().Statements.Nodes)
	}
}

func (prover *prover) executeIf(statement *shimast.IfStatement) bool {
	condition := prover.condition(statement.Expression)
	start, path := prover.branching(), prover.path
	prover.path = appendTerm(path, condition)
	exposed := len(prover.exposures)
	thenStopped := prover.executeStatement(statement.ThenStatement)
	thenEnd := prover.here()
	prover.startFrom(start)
	prover.path = appendTerm(path, smt.Not(condition))

	elseStopped := false

	if statement.ElseStatement != nil {
		taken := prover.takeExposuresBack(exposed)
		elseStopped = prover.executeStatement(statement.ElseStatement)

		exposeAgain(taken)
	}

	switch {
	case thenStopped && elseStopped:
		prover.path = path

		return true
	case thenStopped:
		prover.path = appendTerm(path, smt.Not(condition))
	case elseStopped:
		prover.continueFrom(thenEnd)
		prover.path = appendTerm(path, condition)
	default:
		prover.joinPaths(condition, thenEnd, prover.here())
		prover.path = path
	}

	return false
}

// executeTry runs the try block; the catch block starts from a state where
// everything the try block assigns is unknown, because the exception can come
// from any point. A finally block runs with everything assigned anywhere in
// the statement unknown.
func (prover *prover) executeTry(statement *shimast.TryStatement) bool {
	start, path, newest := prover.branching(), prover.path, prover.newestEpoch
	tryStopped := prover.executeBlock(statement.TryBlock)
	tried := branch{end: prover.here(), stopped: tryStopped}
	stopped := tryStopped

	if statement.CatchClause != nil {
		prover.startFrom(start)
		prover.path = path
		prover.forgetSince(start.epoch, newest)
		stopped = prover.executeCatch(statement, tried)
	}

	prover.path = path
	if statement.FinallyBlock != nil {
		return prover.executeFinally(statement, start, newest) || stopped
	}

	return stopped
}

// branch is where a block of statements ended, and whether every path through
// it stopped.
type branch struct {
	end     pathEnd
	stopped bool
}

// executeCatch runs the catch block from a state where everything the try
// block assigns is unknown, joins its state with the state after the try
// block, and reports whether both stopped.
func (prover *prover) executeCatch(statement *shimast.TryStatement, tried branch) bool {
	prover.havoc(statement.TryBlock, "assigned in a try block")

	if caught := statement.CatchClause.AsCatchClause().VariableDeclaration; caught != nil &&
		caught.Name().Kind != shimast.KindIdentifier {
		prover.declarePattern(caught.AsVariableDeclaration(), unknownValue())
	}

	catchStopped := prover.executeBlock(statement.CatchClause.AsCatchClause().Block)
	caught := branch{end: prover.here(), stopped: catchStopped}

	switch {
	case tried.stopped && caught.stopped:
	case tried.stopped:
		prover.continueFrom(caught.end)
	case caught.stopped:
		prover.continueFrom(tried.end)
	default:
		threw := prover.opaqueValue(smt.Boolean, "whether the try block threw")
		prover.joinPaths(threw.term, caught.end, tried.end)
	}

	return tried.stopped && caught.stopped
}

// executeFinally runs the finally block with everything assigned anywhere in
// the try statement unknown, and reports whether every path through it
// stopped. Otherwise the state after the try statement is the state before
// the finally block, without what the finally block assigns.
func (prover *prover) executeFinally(statement *shimast.TryStatement, start pathEnd, newest int) bool {
	after := prover.here()
	prover.startFrom(start)
	prover.forgetSince(start.epoch, newest)
	prover.havoc(statement.AsNode(), "assigned in a try statement")

	newest = prover.newestEpoch
	if prover.executeBlock(statement.FinallyBlock) {
		return true
	}

	// The finally block ran after what the try and the catch block wrote.
	prover.continueFrom(after)
	prover.forgetSince(after.epoch, newest)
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
	if len(declarations) != singleDeclaration ||
		declarations[settings.FirstElement].Name().Kind != shimast.KindIdentifier {
		return nil
	}

	return declarations[settings.FirstElement].Name()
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

// executeUnknownPart executes a part of such a statement, or assigns the target
// of a loop.
func (prover *prover) executeUnknownPart(part *shimast.Node, why string) {
	if isLoopTarget(part) {
		prover.assign(part, prover.opaqueOf(part, nodeText(prover.file, part)+" ("+why+")"))
	} else {
		prover.executePart(part)
	}
}

// executeUnknownBecause is executeUnknown with the reason the bindings the
// statement assigns are unknown.
func (prover *prover) executeUnknownBecause(statement *shimast.Node, why string) {
	prover.declareLoopInitializer(statement)
	prover.havoc(statement, why)

	if isLoop(statement) {
		prover.runRepeated(statement, func() { prover.executeParts(statement, why) })
	} else {
		prover.executeParts(statement, why)
	}
}

// executeParts runs every part of a statement from the state before it. What
// the part before did to an object can have happened or not.
func (prover *prover) executeParts(statement *shimast.Node, why string) {
	start, path, newest := prover.branching(), prover.path, prover.newestEpoch
	begin := func() {
		prover.startFrom(start)
		prover.path = path
		prover.forgetSince(start.epoch, newest)
	}

	statement.ForEachChild(func(child *shimast.Node) bool {
		begin()

		switch {
		case child.Kind == shimast.KindVariableDeclarationList:
		case assignedExpression(statement) == child:
			// The value it gets is known behind the expression the loop runs over.
		case child.Kind == shimast.KindCaseBlock:
			for _, clause := range child.AsCaseBlock().Clauses.Nodes {
				begin()
				clause.ForEachChild(prover.executePart)
			}
		case iteratesOver(statement, child):
			iterable := prover.value(child)
			prover.implicitRun(statement)
			prover.assignLoopTarget(statement.AsForInOrOfStatement(), iterable)
		default:
			prover.executeUnknownPart(child, why)
		}

		return false
	})

	begin()
}

// iteratesOver reports whether part is the expression a for...in or for...of
// statement runs over.
func iteratesOver(statement, part *shimast.Node) bool {
	return (statement.Kind == shimast.KindForInStatement || statement.Kind == shimast.KindForOfStatement) &&
		statement.AsForInOrOfStatement().Expression == part
}

// assignLoopTarget writes a value of a for...in or for...of loop that the prover
// does not run into the variable, field, element or pattern the loop assigns.
func (prover *prover) assignLoopTarget(loop *shimast.ForInOrOfStatement, iterable value) {
	target := loop.Initializer
	if target.Kind == shimast.KindVariableDeclarationList {
		return
	}

	if loop.Kind == shimast.KindForInStatement || loop.AwaitModifier != nil {
		iterable = unknownValue()
	}

	element, facts := prover.iteratedElement(iterable, target, "element of "+nodeText(prover.file, loop.Expression))
	prover.path = append(appendTerm(prover.path), facts...)
	prover.assign(target, element)
}
