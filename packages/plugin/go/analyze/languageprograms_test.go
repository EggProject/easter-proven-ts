package analyze_test

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"slices"
	"strconv"
	"testing"

	"github.com/samchon/ttsc/packages/ttsc/driver"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/internal/testenvironment"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// languageProgram is a program that tests/language-programs.mjs makes.
type languageProgram struct {
	// Files are the texts of its modules, by their names.
	Files map[string]string `json:"files"`
	// Modules is the kind of modules that the compiler makes.
	Modules string `json:"modules"`
}

// TestLanguagePrograms analyses the programs in the file that the environment
// variable LANGUAGE_PROGRAMS names, each as a project of its own, and writes the
// messages of each beside it. tests/language-programs.test.mjs makes them, starts
// this test and says which ones have to get a message.
func TestLanguagePrograms(test *testing.T) {
	path := os.Getenv("LANGUAGE_PROGRAMS")
	if path == "" {
		test.Skip("tests/language-programs.test.mjs starts this test")
	}

	programs := readLanguagePrograms(test, path)
	solverPath := testenvironment.Z3(test)
	messages := make([][]string, len(programs))

	test.Run("each", func(test *testing.T) {
		for index, program := range programs {
			test.Run(strconv.Itoa(index), func(test *testing.T) {
				test.Parallel()

				// A solver keeps the answers of z3, so two programs that run at the same time cannot
				// share one.
				solver := &smt.Solver{Path: solverPath, Rlimit: settings.ResourceLimit}
				messages[index] = languageMessages(test, program, solver)
			})
		}
	})

	text, encodeError := json.Marshal(messages)
	if encodeError != nil {
		test.Fatal(encodeError)
	}

	const readableByOwner = 0o600

	//nolint:gosec // the path is that of the file that tests/language-run.mjs has just written
	writeError := os.WriteFile(path+".messages", text, readableByOwner)
	if writeError != nil {
		test.Fatal(writeError)
	}
}

// readLanguagePrograms reads the programs in a file.
func readLanguagePrograms(test *testing.T, path string) []languageProgram {
	test.Helper()

	//nolint:gosec // the path is that of the file that tests/language-run.mjs has just written
	text, readError := os.ReadFile(path)
	if readError != nil {
		test.Fatal(readError)
	}

	var programs []languageProgram

	decodeError := json.Unmarshal(text, &programs)
	if decodeError != nil {
		test.Fatal(decodeError)
	}

	return programs
}

// checkedComments follows the kind of modules in the options of the compiler, and has
// it check the types that the comments of a JavaScript file give.
const checkedComments = `","outDir":"dist","allowJs":true,"checkJs":true`

// crashed begins the message of a program on which the plugin stopped with a
// panic.
const crashed = "the plugin crashed: "

// languageMessages analyses one program and returns its messages. A program on
// which the plugin stops does not end the test: it gets a message that says so.
//
//nolint:nonamedreturns // only a named result can be set after a panic
func languageMessages(test *testing.T, program languageProgram, solver *smt.Solver) (messages []string) {
	test.Helper()

	modules := make([]moduleFile, settings.EmptyLength, len(program.Files))
	for _, name := range slices.Sorted(maps.Keys(program.Files)) {
		modules = append(modules, moduleFile{name: name, text: program.Files[name]})
	}

	defer func() {
		if cause := recover(); cause != nil {
			messages = []string{fmt.Sprint(crashed, cause)}
		}
	}()

	result := analyzeModulesAs(test, `"module":"`+program.Modules+checkedComments, modules, solver)

	for _, reported := range result.Diagnostics {
		// The build passes with a warning, so it refuses no program and catches none.
		if reported.Severity == driver.SeverityError {
			messages = append(messages, reported.Message)
		}
	}

	return messages
}
