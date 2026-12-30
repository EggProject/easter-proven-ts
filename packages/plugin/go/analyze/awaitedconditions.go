package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// The code of a package can prove more about the result of a call than its types state. The
// questions about it take seconds, and most calls need no answer, so a call only notes that its
// result can have such conditions. They are asked for when a question depends on the result.

// awaitedConditions are the conditions of the result of a call that nobody has asked for yet.
type awaitedConditions struct {
	function *packageFunction
	// call is the text of the call.
	call   string
	result smt.Term
}

// awaitProvenByPackage notes a call whose result can have conditions that the types of the
// package do not state. The proof is about arguments of the declared types, and nothing else at
// the call asks for a type without a condition. The invariant of a loop needs them at once.
func (prover *prover) awaitProvenByPackage(call *shimast.Node, result value) {
	function := prover.analyzer.packages.called[call]
	if function == nil || function.unstated == nil || !result.isScalar() ||
		!prover.analyzer.takesDeclaredTypes(function.declaration, call.Arguments()) {
		return
	}

	prover.awaited = append(prover.awaited, awaitedConditions{
		function: function, result: result.term, call: nodeText(prover.file, call),
	})

	if prover.carryingLoops > settings.EmptyLength {
		prover.assumeAllAwaited()
	}
}

func (prover *prover) assumeAllAwaited() {
	for index := range prover.awaited {
		prover.assumeProvenByPackage(&prover.awaited[index])
	}

	prover.awaited = nil
}

// assumeAwaited adds the conditions of the results on which an obligation depends, also through
// others. An obligation that is true, or stands among the facts already, needs none.
func (prover *prover) assumeAwaited() {
	if len(prover.awaited) == settings.EmptyLength {
		return
	}

	known := prover.knownFacts()

	var terms []smt.Term

	for index := range prover.obligations {
		if current := &prover.obligations[index]; !known[current.goal.Text] {
			terms = append(append(terms, current.goal), current.path...)
		}
	}

	connected := connectedConstants(terms, prover.hypotheses)

	for index := range prover.awaited {
		if connected[prover.awaited[index].result.Text] {
			prover.assumeProvenByPackage(&prover.awaited[index])
		}
	}
}

func (prover *prover) assumeProvenByPackage(awaited *awaitedConditions) {
	for _, contract := range awaited.function.unstated() {
		prover.hypotheses = append(prover.hypotheses, smt.ApplyPredicate(contract.Predicate, awaited.result))

		// An unrolled loop makes the same call again.
		text := awaited.call + ": " + contract.Label() + ", proven by the code of " + awaited.function.packageName
		if !slices.Contains(prover.hypothesisText, text) {
			prover.hypothesisText = append(prover.hypothesisText, text)
		}
	}
}
