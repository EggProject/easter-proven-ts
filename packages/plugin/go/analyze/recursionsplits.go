package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// One part of the call graph can hold several recursions, also of several files, because it
// is enough that each code can reach each other one. Each recursion without a proof gets a
// message of its own: the calls from one code to another one are reported, then taken out,
// and what is left is judged again.

// codePair is a code and one that it runs.
type codePair struct {
	from, code *shimast.Node
}

func (run *codeRun) pair() codePair { return codePair{from: run.from, code: run.code} }

// reportRecursions reports the recursions of a part that is not proven to end.
func (proof *recursionProof) reportRecursions(part *recursivePart, missing *obstacle) {
	judged := map[codePair]bool{}

	for parts := []judgedPart{{part: part, missing: missing}}; len(parts) > settings.EmptyLength; {
		current := parts[settings.FirstElement]
		parts = parts[singleMember:]

		reported := proof.reportRecursion(
			current.part, proof.reportedRun(current.part, judged), current.missing,
		)

		for _, rest := range current.part.without(reported) {
			if ends, reason := proof.wouldEnd(rest); !ends {
				parts = append(parts, judgedPart{part: rest, missing: reason})
			}
		}
	}
}

// judgedPart is a part that is not proven to end, with the place where its proof failed.
type judgedPart struct {
	part    *recursivePart
	missing *obstacle
}

// wouldEnd is ends for calls that are a part of a larger recursion, which is reported: no
// check is emitted for them.
func (proof *recursionProof) wouldEnd(part *recursivePart) (bool, *obstacle) {
	structures := proof.analyzer.structures
	proven := slices.Clone(structures.proven)
	ends, missing := proof.ends(part)
	structures.proven = proven

	return ends, missing
}

// reportedRun is the first call of a part whose shortest way back to its own code is not
// proven to end, or the first call when only several ways together have no end. judged keeps
// what is known about the ways.
func (proof *recursionProof) reportedRun(part *recursivePart, judged map[codePair]bool) codeRun {
	for _, run := range part.runs {
		ends, isJudged := judged[run.pair()]
		if !isJudged {
			ends, _ = proof.wouldEnd(part.shortestCycle(run))
			judged[run.pair()] = ends
		}

		if !ends {
			return run
		}
	}

	return part.runs[settings.FirstElement]
}

// shortestCycle is the part with only the codes of the shortest chain from a call back to
// its code, and the calls along this chain.
func (part *recursivePart) shortestCycle(first codeRun) *recursivePart {
	cameFrom := part.shortestWays(first)
	pairs := map[codePair]bool{first.pair(): true}
	codes := []*shimast.Node{first.from}

	for code := first.from; code != first.code && cameFrom[code] != nil; code = cameFrom[code] {
		pairs[codePair{from: cameFrom[code], code: code}] = true
		codes = append(codes, cameFrom[code])
	}

	return &recursivePart{codes: codes, runs: slices.DeleteFunc(slices.Clone(part.runs), func(run codeRun) bool {
		return !pairs[run.pair()]
	})}
}

// without are the parts that are left when the calls from one code to another one are taken
// out, and everything else that the place of the message runs: it has its message.
func (part *recursivePart) without(removed codeRun) []*recursivePart {
	runs := slices.DeleteFunc(slices.Clone(part.runs), func(run codeRun) bool {
		return run.pair() == removed.pair() || run.site == removed.site
	})
	forward, backward := map[*shimast.Node][]*shimast.Node{}, map[*shimast.Node][]*shimast.Node{}

	for _, run := range runs {
		forward[run.from] = append(forward[run.from], run.code)
		backward[run.code] = append(backward[run.code], run.from)
	}

	// The codes in the order in which a search along the calls leaves them, the last one
	// first: a search against the calls then meets one strongly connected part after another
	// (Kosaraju).
	var left []*shimast.Node

	seen := map[*shimast.Node]bool{}
	for _, code := range part.codes {
		left = reached(forward, code, seen, left)
	}

	slices.Reverse(left)
	clear(seen)

	parts := make([]*recursivePart, settings.EmptyLength, len(left))
	for _, code := range left {
		if codes := reached(backward, code, seen, nil); len(codes) > settings.EmptyLength {
			parts = append(parts, partOf(part, codes, runs))
		}
	}

	parts = slices.DeleteFunc(parts, func(rest *recursivePart) bool { return len(rest.runs) == settings.EmptyLength })
	slices.SortStableFunc(parts, func(one, other *recursivePart) int {
		return slices.Index(runs, one.runs[settings.FirstElement]) -
			slices.Index(runs, other.runs[settings.FirstElement])
	})

	return parts
}

// reached adds the codes that a code reaches and that were not seen before, each one behind
// the codes that it reaches itself.
func reached(
	next map[*shimast.Node][]*shimast.Node, code *shimast.Node, seen map[*shimast.Node]bool, found []*shimast.Node,
) []*shimast.Node {
	if seen[code] {
		return found
	}

	seen[code] = true
	for _, following := range next[code] {
		found = reached(next, following, seen, found)
	}

	return append(found, code)
}

// partOf is a part with some codes of a larger one, in its order, and the runs between them.
func partOf(whole *recursivePart, codes []*shimast.Node, runs []codeRun) *recursivePart {
	return &recursivePart{
		codes: slices.DeleteFunc(slices.Clone(whole.codes), func(code *shimast.Node) bool {
			return !slices.Contains(codes, code)
		}),
		runs: slices.DeleteFunc(slices.Clone(runs), func(run codeRun) bool {
			return !slices.Contains(codes, run.from) || !slices.Contains(codes, run.code)
		}),
	}
}
