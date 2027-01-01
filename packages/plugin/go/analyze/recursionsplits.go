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

func (run *graphRun) pair() codePair { return codePair{from: run.from, code: run.code} }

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
	proven, pageWalks := slices.Clone(structures.proven), slices.Clone(structures.pageWalks)
	ends, missing := proof.ends(part)
	structures.proven, structures.pageWalks = proven, pageWalks

	return ends, missing
}

// reportedRun is the first call of a part whose shortest way back to its own code is not
// proven to end, or the first call when only several ways together have no end. judged keeps
// what is known about the ways.
func (proof *recursionProof) reportedRun(part *recursivePart, judged map[codePair]bool) graphRun {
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
func (part *recursivePart) shortestCycle(first graphRun) *recursivePart {
	cameFrom := part.shortestWays(first)
	pairs := map[codePair]bool{first.pair(): true}
	codes := []*shimast.Node{first.from}

	for code := first.from; code != first.code && cameFrom[code] != nil; code = cameFrom[code] {
		pairs[codePair{from: cameFrom[code], code: code}] = true
		codes = append(codes, cameFrom[code])
	}

	return &recursivePart{codes: codes, runs: slices.DeleteFunc(slices.Clone(part.runs), func(run graphRun) bool {
		return !pairs[run.pair()]
	})}
}

// without are the parts that are left when the calls from one code to another one are taken
// out, and everything else that the place of the message runs: it has its message.
func (part *recursivePart) without(removed graphRun) []*recursivePart {
	runs := slices.DeleteFunc(slices.Clone(part.runs), func(run graphRun) bool {
		return run.pair() == removed.pair() || run.site == removed.site
	})

	return circles(part.codes, runs)
}

// circles are the strongly connected parts of some calls between some codes.
func circles(codes []*shimast.Node, runs []graphRun) []*recursivePart {
	next := map[*shimast.Node][]*shimast.Node{}
	for _, run := range runs {
		next[run.from] = append(next[run.from], run.code)
	}

	return circlesBetween(codes, runs, partsOfCalls(codes, next))
}

// circlesBetween are the strongly connected parts that have a call inside, in the order of the
// calls, from the number of the part of each code.
func circlesBetween(codes []*shimast.Node, runs []graphRun, numbers map[*shimast.Node]int) []*recursivePart {
	var parts []*recursivePart

	circles := make([]*recursivePart, len(codes))
	inside := slices.DeleteFunc(runs, func(run graphRun) bool { return numbers[run.from] != numbers[run.code] })

	for _, run := range inside {
		number := numbers[run.from]
		if circles[number] == nil {
			circles[number] = &recursivePart{codes: nil, runs: nil}
			parts = append(parts, circles[number])
		}

		circles[number].runs = append(circles[number].runs, run)
	}

	for _, code := range codes {
		if circle := circles[numbers[code]]; circle != nil {
			circle.codes = append(circle.codes, code)
		}
	}

	return parts
}
