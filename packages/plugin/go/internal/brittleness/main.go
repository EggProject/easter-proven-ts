// Command brittleness checks a project like the plugin and asks z3 every proof again with
// other seeds, another order and other names, as an unrelated change of the program gives
// them. It fails when a proof is lost, comes too near to its limit, or varies too much. It
// also prints the time and the memory of our own code and those of z3 apart. It is a tool for
// this repository: the plugin neither runs nor contains it, and no project gets a setting
// from it (docs/ci.md, docs/performance.md).
package main

import (
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/samchon/ttsc/packages/ttsc/driver"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/analyze"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/configuration"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/solvers"
)

const usage = `usage: brittleness <folder of a project>
Exit codes: 0 no proof is brittle, 1 a proof is brittle, 2 the project or z3 cannot be read.`

// The exit codes.
const (
	exitSound   = 0
	exitBrittle = 1
	exitFailure = 2
)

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
func measure(directory string, output io.Writer) (bool, error) {
	binary, locateError := solvers.Locate(solvers.Z3, directory)
	if locateError != nil {
		return false, fmt.Errorf("locating z3: %w", locateError)
	}

	verifyError := binary.Verify()
	if verifyError != nil {
		return false, fmt.Errorf("verifying z3: %w", verifyError)
	}

	records, makeError := os.MkdirTemp("", settings.ProjectName+"-brittleness-")
	if makeError != nil {
		return false, fmt.Errorf("making the folder of the questions: %w", makeError)
	}

	questions, recordError := recorded(directory, binary.Executable, records)

	removeError := os.RemoveAll(records)

	recordError = errors.Join(recordError, removeError)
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

// recorded analyses the project and returns the different questions that the plugin gave z3.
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
		return nil, nil
	}

	recorder, writeError := writeRecorder(executable, records)
	if writeError != nil {
		return nil, writeError
	}

	solver := &smt.Solver{Path: recorder, Rlimit: settings.ResourceLimit}
	analyze.New(program, directory, configuration.Defaults(), solver).WithoutRuntimeChecks().Run()

	closeError := program.Close()
	if closeError != nil {
		return nil, fmt.Errorf("closing %s: %w", directory, closeError)
	}

	return readQuestions(records)
}

// The ends of the names of the files with a question and with its answer.
const (
	questionExtension = ".smt2"
	answerExtension   = ".answer"
)

// writeRecorder writes a program that stands in for z3: it keeps each question and its
// answer, with the steps, in the folder of the records.
func writeRecorder(executable, records string) (string, error) {
	recorder := filepath.Join(records, "z3")
	script := "#!/bin/sh\nfile=$(mktemp " + quoted(filepath.Join(records, "XXXXXXXX")) + ")\n" +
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

// readQuestions reads the recorded questions, each once.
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
