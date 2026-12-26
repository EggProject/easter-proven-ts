package analyze

import (
	shimast "github.com/microsoft/typescript-go/shim/ast"
)

// generatorLoopEnds says for a loop that belongs directly to a generator function
// whether each step of the generator that runs in it ends, and why that is not
// proven. It decides nothing when the rules for every other loop have to answer.
func (*prover) generatorLoopEnds(_ *shimast.Node) (bool, bool, string) {
	return false, false, ""
}
