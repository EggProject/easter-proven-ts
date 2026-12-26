package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/diagnostic"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// startedUse is a call among the elements of the array Promise.all gets that
// still uses a value after its first await: it goes on while the elements after
// it are evaluated.
type startedUse struct {
	awaited *shimast.Node
	callee  string
}

// starts records the values such a call uses until its promise settles.
func (walker *ownershipWalker) starts(node *shimast.Node, lent *lentArgument) {
	if !walker.isStartedElement(node) {
		return
	}

	for _, current := range lent.holders {
		if current.mutable {
			walker.state.started.set(current, startedUse{
				callee: nodeText(walker.file, calleeOf(node)), awaited: lent.effect.awaited,
			})
		}
	}
}

// abandons records the values that a call can go on using after the code that
// waits for it got an error: the catch clause and the finally block around it
// run meanwhile, here or in the caller.
func (walker *ownershipWalker) abandons(node *shimast.Node, lent *lentArgument) {
	for _, current := range lent.holders {
		if current.mutable {
			walker.abandoned[current] = startedUse{
				callee: nodeText(walker.file, calleeOf(node)), awaited: lent.effect.awaited,
			}
		}

		if effect := walker.effectOn(current); effect != nil {
			effect.abandoned = true
		}
	}
}

// goesOnInto adds what the abandoned calls still use to the state behind an error.
func (walker *ownershipWalker) goesOnInto(thrown *ownershipState) {
	for current, use := range walker.abandoned {
		if !thrown.started.has(current) {
			thrown.started.set(current, use)
		}
	}
}

// canAbandon reports whether a call that is awaited where it is written can
// still run after that await failed. Promise.all is rejected with the first
// error and does not wait for the other promises, and when an element behind
// the call throws, nothing waits for its promise. abandoned says that the
// function that is called leaves such a call behind.
func canAbandon(node *shimast.Node, abandoned bool) bool {
	placed := outerParent(node)

	return abandoned || placed.parent != nil && placed.parent.Kind == shimast.KindArrayLiteralExpression
}

// outlasts reports whether a call can use a value after the code behind it goes
// on: nothing waits for its promise, or that code runs after an error.
func (value valueDisturbance) outlasts(analyzer *Analyzer, call, function *shimast.Node) bool {
	return value.later && (!settlesHere(analyzer, call, function) ||
		value.changed && canAbandon(call, value.abandoned) && isFailureSeen(call))
}

// isFailureSeen reports whether code of the function around a node runs after
// the node failed.
func isFailureSeen(node *shimast.Node) bool {
	return afterFailure(node, func(_ *shimast.Node) bool { return true })
}

// isFailureIgnored reports whether the function around a node can end without
// an error after the node failed.
func (analyzer *Analyzer) isFailureIgnored(node *shimast.Node) bool {
	return afterFailure(node, func(block *shimast.Node) bool {
		leaves, known := analyzer.leavingBlocks[block]
		if !known {
			leaves = leavesEarly(block)
			analyzer.leavingBlocks[block] = leaves
		}

		if block.Parent.Kind == shimast.KindTryStatement {
			return leaves
		}

		statements := block.Statements()

		return leaves || len(statements) == settings.EmptyLength ||
			statements[len(statements)-singleArgument].Kind != shimast.KindThrowStatement
	})
}

// afterFailure asks about the blocks that run after a node failed: those of the
// catch clauses and the finally blocks around it in its function.
func afterFailure(node *shimast.Node, holds func(block *shimast.Node) bool) bool {
	for current := node; current.Parent != nil && !shimast.IsFunctionLike(current); current = current.Parent {
		if slices.ContainsFunc([]*shimast.Node{finallyAfter(current), catchAfter(current)},
			func(block *shimast.Node) bool { return block != nil && holds(block) }) {
			return true
		}
	}

	return false
}

// catchAfter is the block of the catch clause behind the try block a node is,
// or nil.
func catchAfter(block *shimast.Node) *shimast.Node {
	if block.Parent.Kind != shimast.KindTryStatement {
		return nil
	}

	statement := block.Parent.AsTryStatement()
	if statement.TryBlock != block || statement.CatchClause == nil {
		return nil
	}

	return statement.CatchClause.AsCatchClause().Block
}

// leavesEarly reports whether code has a return, a break or a continue outside
// nested functions.
func leavesEarly(node *shimast.Node) bool {
	return node.Kind == shimast.KindReturnStatement || node.Kind == shimast.KindBreakStatement ||
		node.Kind == shimast.KindContinueStatement ||
		!shimast.IsFunctionLike(node) && node.ForEachChild(leavesEarly)
}

// isStartedElement reports whether a call is written as an element of the
// array Promise.all or Promise.allSettled gets.
func (walker *ownershipWalker) isStartedElement(node *shimast.Node) bool {
	placed := outerParent(node)

	return placed.parent != nil && placed.parent.Kind == shimast.KindArrayLiteralExpression &&
		walker.analyzer.settlesInArray(placed.parent, walker.function)
}

// disturbsStarted reports a value that is changed or given away while a call
// that was started still uses it. Two such calls are compared as a pair
// (settledTogether).
func (walker *ownershipWalker) disturbsStarted(node *shimast.Node, holders []*holder) {
	if walker.summary != nil || walker.state.started.length == settings.EmptyLength || walker.reported[node] {
		return
	}

	for _, current := range holders {
		use, found := walker.state.started.get(current)
		if !found {
			continue
		}

		walker.reported[node] = true
		walker.report(node, diagnostic.SecondHolder,
			nodeText(walker.file, node)+" is changed or given away while "+use.callee+
				" still uses it: that call was started before, and goes on after its await at "+
				walker.analyzer.location(sourceFileOf(use.awaited), use.awaited),
			"await the first call before, or pass a new object with the same fields")

		return
	}
}
