// Command brittleness checks a project like the plugin and asks z3 every proof again with
// other seeds, another order and other names, as an unrelated change of the program gives
// them. It fails when a proof is lost, comes too near to its limit, or varies too much. It
// also prints the time and the memory of our own code and those of z3 apart. It is a tool for
// this repository: the plugin neither runs it nor is built from it, and no project gets a
// setting from it (docs/ci.md, docs/performance.md). It does not read the option "exclude", so the
// proofs about an excluded package are checked too.
package main

import (
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"

	"github.com/samchon/ttsc/packages/ttsc/driver"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/analyze"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/configuration"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/solvers"
)

const usage = `usage: brittleness <folder of a project>
Exit codes: 0 no proof is brittle, 1 a proof is brittle, 2 the project or z3 cannot be read.
A configuration with an error gives 0 and a message: the plugin asks nothing then.`

// The exit codes.
const (
	exitSound   = 0
	exitBrittle = 1
	exitFailure = 2
)

// singleSignal is how many signals wait: the first one ends the program.
const singleSignal = 1

// argumentCount is the number of arguments with the name of the program.
const argumentCount = 2

func main() {
	if len(os.Args) != argumentCount {
		log.Print(usage)
		os.Exit(exitFailure)
	}

	brittle, measureError := measure(os.Args[settings.SecondArgument], os.Stdout)

	switch {
	case measureError != nil:
		log.Print(measureError)
		os.Exit(exitFailure)
	case brittle:
		os.Exit(exitBrittle)
	default:
		os.Exit(exitSound)
	}
}

// measure checks a project, writes what it found, and reports whether a proof is brittle.
func measure(folder string, output io.Writer) (bool, error) {
	// The search for z3 goes up from the folder, and ttsc reads a relative path of the
	// configuration from the folder of the project: both need the whole path.
	directory, absoluteError := filepath.Abs(folder)
	if absoluteError != nil {
		return false, fmt.Errorf("finding %s: %w", folder, absoluteError)
	}

	binary, locateError := solvers.Locate(solvers.Z3, directory)
	if locateError != nil {
		return false, fmt.Errorf("locating z3: %w", locateError)
	}

	verifyError := binary.Verify()
	if verifyError != nil {
		return false, fmt.Errorf("verifying z3: %w", verifyError)
	}

	questions, recordError := askedOnce(directory, binary.Executable)
	if recordError != nil {
		return false, recordError
	}

	// Before the variants, which are no work of the plugin.
	costs, costsError := costsSoFar()
	if costsError != nil {
		return false, costsError
	}

	return report(questions, askVariants(binary.Executable, questions), costs, output)
}

// askedOnce gives the questions of recorded, and removes the folder that held them, also when
// the analysis crashes or the run is interrupted.
func askedOnce(directory, executable string) ([]question, error) {
	records, makeError := os.MkdirTemp("", settings.ProjectName+"-brittleness-")
	if makeError != nil {
		return nil, fmt.Errorf("making the folder of the questions: %w", makeError)
	}

	defer removeRecords(records)

	stopWaiting := removeWhenInterrupted(records)
	defer stopWaiting()

	return recorded(directory, executable, records)
}

// removeWhenInterrupted removes the folder of the questions when a signal ends the program, and
// returns what stops to wait for one.
func removeWhenInterrupted(records string) func() {
	interrupted := make(chan os.Signal, singleSignal)
	signal.Notify(interrupted, os.Interrupt, syscall.SIGTERM)

	go func() {
		for received := range interrupted {
			removeRecords(records)
			endBy(received)
		}
	}()

	return func() {
		signal.Stop(interrupted)
		close(interrupted)
	}
}

// removeRecords removes the folder of the questions; a failure is reported on stderr.
func removeRecords(records string) {
	//nolint:gosec // os.MkdirTemp made this folder
	removeError := os.RemoveAll(records)
	if removeError != nil {
		log.Print(removeError)
	}
}

// endBy ends this process by a signal, as without the clean-up before it.
func endBy(received os.Signal) {
	signal.Reset(received)

	process, findError := os.FindProcess(os.Getpid())
	if findError == nil {
		findError = process.Signal(received)
	}

	if findError != nil {
		log.Print(findError)
	}
}

// recorded analyses the project in an absolute folder and returns the different questions that
// the plugin gave z3.
func recorded(directory, executable, records string) ([]question, error) {
	var options driver.LoadProgramOptions

	program, diagnostics, loadError := driver.LoadProgram(
		directory, filepath.Join(directory, settings.ConfigurationFile), options,
	)
	if loadError != nil {
		return nil, fmt.Errorf("loading %s: %w", directory, loadError)
	}

	// The plugin asks nothing about a project whose configuration has an error.
	if len(diagnostics) > settings.EmptyLength {
		//nolint:gosec // the text goes to the terminal of the person who named the project
		log.Printf(
			"the configuration has an error, so there is no question: %s", diagnostics[settings.FirstElement].Message,
		)

		return nil, nil
	}

	recorder, writeError := writeRecorder(executable, records)
	if writeError != nil {
		return nil, writeError
	}

	solver := &smt.Solver{Path: recorder, Rlimit: settings.ResourceLimit}
	result := analyze.New(program, directory, configuration.Defaults(), solver).WithoutRuntimeChecks().Run()

	closeError := program.Close()
	if closeError != nil {
		return nil, fmt.Errorf("closing %s: %w", directory, closeError)
	}

	failureError := solverFailure(result.Diagnostics)
	if failureError != nil {
		return nil, failureError
	}

	return readQuestions(records)
}

// solverFailure is the first diagnostic that says that z3 gave no answer at all, as an error, or
// nil. Without it a recorder that does not run, or that a full disk stops, would leave no
// question or no answer, and the program would report that no proof is brittle. Spacer has a
// text of its own for it, behind its limit.
func solverFailure(diagnostics []driver.Diagnostic) error {
	spacerFailed := "(rlimit " + strconv.Itoa(settings.SpacerLimit) + ") failed: "

	for _, reported := range diagnostics {
		if strings.Contains(reported.Message, "the solver failed") || strings.Contains(reported.Message, spacerFailed) {
			return &smt.OutputError{Message: reported.Message}
		}
	}

	return nil
}

// The ends of the names of the files with a question and with its answer.
const (
	questionExtension = ".smt2"
	answerExtension   = ".answer"
)

// writeRecorder writes a program that stands in for z3: it keeps each question and its
// answer, with the steps, in the folder of the records. It stops when it cannot keep the
// question, so that the plugin gets no answer and the question is not missed.
func writeRecorder(executable, records string) (string, error) {
	recorder := filepath.Join(records, "z3")
	script := "#!/bin/sh\nset -e\nfile=$(mktemp " + quoted(filepath.Join(records, "XXXXXXXX")) + ")\n" +
		`cat > "$file` + questionExtension + `"` + "\n" +
		`{ cat "$file` + questionExtension + `"; echo ` + quoted(strings.TrimSpace(stepsCommand)) + "; } | " +
		quoted(executable) + ` "$@" | tee "$file` + answerExtension + `"` + "\n"

	//nolint:gosec // the analysis runs this file, so it must be executable
	writeError := os.WriteFile(recorder, []byte(script), settings.PrivateExecutableMode)
	if writeError != nil {
		return "", fmt.Errorf("writing the recorder: %w", writeError)
	}

	return recorder, nil
}

// quoted is a text as one word of a POSIX shell command.
func quoted(text string) string {
	// A single quote ends the word, adds an escaped quote and opens the next.
	const quote, escapedQuote = "'", `'\''`

	return quote + strings.ReplaceAll(text, quote, escapedQuote) + quote
}

// readQuestions reads the recorded questions, each once, in the order of their texts: the
// names of the files are random, and the same project gives the same report.
func readQuestions(records string) ([]question, error) {
	files, globError := filepath.Glob(filepath.Join(records, "*"+questionExtension))
	if globError != nil {
		return nil, fmt.Errorf("looking for the questions: %w", globError)
	}

	known := map[string]bool{}

	var questions []question

	for _, file := range files {
		//nolint:gosec // the recorder wrote this file into a folder of this process
		script, scriptError := os.ReadFile(file)
		output, outputError := os.ReadFile(strings.TrimSuffix(file, questionExtension) + answerExtension)

		readError := errors.Join(scriptError, outputError)
		if readError != nil {
			return nil, fmt.Errorf("reading a question: %w", readError)
		}

		if !known[string(script)] {
			known[string(script)] = true
			questions = append(questions, question{script: string(script), first: readAnswer(string(output))})
		}
	}

	slices.SortFunc(questions, func(first, second question) int { return strings.Compare(first.script, second.script) })

	return questions, nil
}

// askVariants asks z3 the variants of every proof, as many side by side as the computer has
// processors. That changes the time and never the steps.
func askVariants(executable string, questions []question) []measured {
	results := make([]measured, len(questions))
	places := make(chan struct{}, runtime.GOMAXPROCS(settings.EmptyLength))

	var waiting sync.WaitGroup

	for index := range questions {
		results[index] = measured{question: questions[index], variants: nil}
		results[index].ask(executable, places, &waiting)
	}

	waiting.Wait()

	return results
}

// ask starts to ask z3 the variants of a question that it proved.
func (current *measured) ask(executable string, places chan struct{}, waiting *sync.WaitGroup) {
	if !current.isProof(current.first) {
		return
	}

	current.variants = make([]answer, settings.BrittlenessVariants)

	var seed uint64

	for index := range current.variants {
		// The seed of the question itself is zero.
		seed++
		variant := current.variant(seed)

		waiting.Go(func() {
			places <- struct{}{}

			defer func() { <-places }()

			current.variants[index] = ask(executable, variant)
		})
	}
}

// ask gives z3 a script. A failure to run it is an answer without a proof, so it is reported.
func ask(executable, script string) answer {
	//nolint:gosec,noctx // the verified z3 is bounded by the limit of steps in the script
	command := exec.Command(executable, "-in", "-smt2")
	command.Stdin = strings.NewReader(script + stepsCommand)
	command.Env = []string{}

	output, runError := command.Output()
	if _, isExit := errors.AsType[*exec.ExitError](runError); runError != nil && !isExit {
		return answer{status: runError.Error(), steps: settings.EmptyLength}
	}

	return readAnswer(string(output))
}
