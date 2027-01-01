package analyze

import (
	"slices"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// independentPart is a part of the candidates of a loop, with everything known
// that is connected to it by a constant.
type independentPart struct {
	candidates []candidate
	known      []int
	path       []smt.Term
}

// independentParts divides the candidates of a loop, after the replacements, so
// that no two parts are connected by a constant, also not through a hypothesis: a
// counter and a text, for example. z3 decides each part alone in fewer steps than
// all together, because it looks for no value of what the part does not mention.
func (prover *prover) independentParts(
	known []int,
	path []smt.Term,
	candidates []candidate,
	replacements map[string]smt.Term,
) []independentPart {
	connections := slices.Concat(prover.hypothesesAt(known, nil), path)
	for index := range candidates {
		connections = append(connections, smt.Substitute(candidates[index].term, replacements))
	}

	var parts []independentPart

	for len(candidates) > settings.EmptyLength {
		first := smt.Substitute(candidates[settings.FirstElement].term, replacements)
		constants := connectedConstants([]smt.Term{first}, connections)
		isOutside := func(current smt.Term) bool { return !isConnected(current, constants) }

		part := independentPart{
			candidates: slices.DeleteFunc(slices.Clone(candidates), func(current candidate) bool {
				return isOutside(smt.Substitute(current.term, replacements))
			}),
			known: slices.DeleteFunc(slices.Clone(known), func(position int) bool {
				return isOutside(prover.hypotheses[position])
			}),
			path: slices.DeleteFunc(slices.Clone(path), isOutside),
		}

		parts = append(parts, part)
		candidates = without(candidates, part.candidates)
	}

	return parts
}

// isConnected reports whether a term mentions one of the constants or none at
// all. A term without a constant, such as false, belongs to every part.
func isConnected(current smt.Term, constants map[string]bool) bool {
	return mentionsAny(current, constants) || mentionsOnly(current, settings.EmptyLength)
}

// holding are the candidates that hold after the replacements, assuming the
// hypotheses at the known positions and a path. Each independent part is decided
// alone. When the rest of what is known can never be true, every candidate holds,
// and a part can still drop one: Spacer, which gets the whole path with everything that is
// connected to it, proves that case.
func (prover *prover) holding(
	known []int,
	path []smt.Term,
	candidates []candidate,
	replacements map[string]smt.Term,
) []candidate {
	remaining := candidates

	for _, part := range prover.independentParts(known, path, candidates, replacements) {
		remaining = without(remaining, without(part.candidates, prover.partHolding(&part, replacements)))
	}

	return remaining
}
