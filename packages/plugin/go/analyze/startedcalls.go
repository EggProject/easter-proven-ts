package analyze

import (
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
