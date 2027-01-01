package analyze

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/internal/testenvironment"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

const (
	// walkSign begins the line with the name of a program in testdata, fileSign the line with the
	// name of a further file of it.
	walkSign = "=== "
	fileSign = "--- "
)

// walkErrors are the errors of a program, whose first file is main.ts.
func walkErrors(test *testing.T, program string) []string {
	test.Helper()

	texts := map[string]string{}

	name, rest := mainFile, program

	for found := true; found; {
		var text string

		text, rest, found = strings.Cut(rest, newline+fileSign)
		texts[name] = text
		name, rest, _ = strings.Cut(rest, newline)
	}

	analyzer := loadedFiles(test, texts)
	analyzer.solver = &smt.Solver{Path: testenvironment.Z3(test), Rlimit: settings.ResourceLimit}

	var errors []string

	for _, reported := range analyzer.Run().Diagnostics {
		if reported.IsError() {
			errors = append(errors, reported.Message)
		}
	}

	return errors
}

// eachWalk runs every program of a file in testdata on its own.
func eachWalk(test *testing.T, file string, judge func(test *testing.T, errors []string)) {
	test.Helper()

	written, readError := fs.ReadFile(os.DirFS("testdata"), filepath.ToSlash(file))
	if readError != nil {
		test.Fatal(readError)
	}

	_, rest, found := strings.Cut(newline+strings.TrimSpace(string(written)), newline+walkSign)
	for found {
		var program string

		program, rest, found = strings.Cut(rest, newline+walkSign)
		name, text, _ := strings.Cut(program, newline)

		test.Run(name, func(test *testing.T) {
			test.Parallel()
			judge(test, walkErrors(test, text))
		})
	}
}

// TestCorrectWalksOverStructures verifies that a walk over parts that is written in another usual
// form has no message.
func TestCorrectWalksOverStructures(test *testing.T) {
	test.Parallel()
	eachWalk(test, "structures-refused-correct.txt", func(test *testing.T, errors []string) {
		test.Helper()

		if len(errors) > settings.EmptyLength {
			test.Error(strings.Join(errors, newline))
		}
	})
}

// TestWrongWalksOverStructures verifies that the same forms keep their message when one line of
// them closes a cycle or goes back.
func TestWrongWalksOverStructures(test *testing.T) {
	test.Parallel()
	eachWalk(test, "structures-refused-wrong.txt", func(test *testing.T, errors []string) {
		test.Helper()

		if len(errors) == settings.EmptyLength {
			test.Error("the program has no message")
		}
	})
}
