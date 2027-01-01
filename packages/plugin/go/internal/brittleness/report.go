package main

import (
	"fmt"
	"io"
	"maps"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// cost is the processor time and the most memory, in bytes, of some processes.
type cost struct {
	processor time.Duration
	memory    int64
}

// costs are those of our own code and those of z3, which runs as a child process.
type costs struct{ own, solver cost }

// costsSoFar reads what this process and its children have used. Linux counts the memory of
// this process for a child that it starts, so the memory of z3 is only an upper bound.
func costsSoFar() (costs, error) {
	own, ownError := costOf(syscall.RUSAGE_SELF)
	if ownError != nil {
		return costs{}, ownError
	}

	solver, solverError := costOf(syscall.RUSAGE_CHILDREN)

	return costs{own: own, solver: solver}, solverError
}

func costOf(processes int) (cost, error) {
	var used syscall.Rusage

	usageError := syscall.Getrusage(processes, &used)
	if usageError != nil {
		return cost{}, fmt.Errorf("reading the used resources: %w", usageError)
	}

	memory := used.Maxrss
	// macOS gives bytes, and Linux kilobytes.
	if runtime.GOOS != "darwin" {
		memory *= settings.BytesInKilobyte
	}

	return cost{
		processor: time.Duration(used.Utime.Nano() + used.Stime.Nano()),
		memory:    memory,
	}, nil
}

// kind is what the questions with the same limit have in common.
type kind struct {
	questions, proofs, undecided int
	steps, most                  uint64
}

// report writes the costs, the questions of each limit and every brittle proof, and reports
// whether there is one.
func report(questions []question, results []measured, used costs, output io.Writer) (bool, error) {
	costsLine := fmt.Sprintf(
		"%d questions; processor time: own code %.2f s, z3 %.2f s; peak memory: own code %d MB, z3 at most %d MB",
		len(questions), used.own.processor.Seconds(), used.solver.processor.Seconds(),
		used.own.memory/settings.BytesInMegabyte, used.solver.memory/settings.BytesInMegabyte,
	)

	kinds := kindsOf(results)
	lines := make([]string, settings.EmptyLength, len(kinds))

	for _, limit := range slices.Sorted(maps.Keys(kinds)) {
		lines = append(lines, kinds[limit].line(limit))
	}

	defects := defectsOf(results)

	_, writeError := fmt.Fprintln(output, strings.Join(slices.Concat([]string{costsLine}, lines, defects), "\n"))
	if writeError != nil {
		return false, fmt.Errorf("writing the report: %w", writeError)
	}

	return len(defects) > settings.EmptyLength, nil
}

// kindsOf are the questions by their limit.
func kindsOf(results []measured) map[uint64]*kind {
	kinds := map[uint64]*kind{}

	for index := range results {
		limit := results[index].limit()
		if kinds[limit] == nil {
			kinds[limit] = new(kind)
		}

		kinds[limit].add(&results[index])
	}

	return kinds
}

// defectsOf says what is wrong with each brittle question, with its script.
func defectsOf(results []measured) []string {
	var defects []string

	for index := range results {
		for _, defect := range results[index].defects() {
			defects = append(defects, "brittle: "+defect+"\n"+results[index].script)
		}
	}

	return defects
}

// add counts a question.
func (found *kind) add(current *measured) {
	found.questions++
	found.steps += current.first.steps

	if !current.isDecided() {
		found.undecided++

		return
	}

	if current.isProof(current.first) {
		found.proofs++
	}

	for _, steps := range current.steps() {
		found.most = max(found.most, uint64(steps))
	}
}

// line describes the questions with a limit.
func (found *kind) line(limit uint64) string {
	return fmt.Sprintf(
		"limit %d: %d questions, %d of them proofs, %d undecided, %d steps; "+
			"the most of a decided one, with the variants: %d",
		limit, found.questions, found.proofs, found.undecided, found.steps, found.most,
	)
}
