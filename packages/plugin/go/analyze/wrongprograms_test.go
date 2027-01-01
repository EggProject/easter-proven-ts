package analyze_test

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/internal/testenvironment"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// twinPrefix begins the name of a value that stands in the correct twin of a
// program in the place of the value without it: "twinCode" for "code".
const twinPrefix = "twin"

// place is a place of a text that a value fills.
var place = regexp.MustCompile(`\{[a-zA-Z]+\}`)

type (
	// written are the families of tests/wrong-programs/programs.json. Every
	// program of them returns a value that breaks its condition, and every
	// correct twin returns none: tests/wrong-programs.test.mjs runs them all.
	written struct {
		Families map[string]family `json:"families"`
		// OutsideTypes declare a package whose code is not visible.
		OutsideTypes []string `json:"outsideTypes"`
		// Shop is a module of the project that a program can import.
		Shop []string `json:"shop"`
	}
	// values stand in the places of a text, by the names of the places.
	values map[string]string
	// names are the names of the values, by their axes.
	names map[string]string
	// family is a text and the axes whose values fill its places.
	family struct {
		Text []string                     `json:"text"`
		Axes map[string]map[string]values `json:"axes"`
		// Skip are combinations that make no wrong program.
		Skip []names `json:"skip"`
		// Silent are the known holes: wrong programs that pass without a
		// diagnostic, each with an issue.
		Silent []names `json:"silent"`
		// Refused are the correct twins that get a diagnostic nevertheless.
		Refused []names `json:"refused"`
		// Endless are the correct twins of which nothing shows that every
		// function ends, for example because the code of the package is missing.
		Endless []names `json:"endNotProven"`
	}
	// wrongProgram is one program of a family.
	wrongProgram struct {
		names  names
		values values
	}
)

// combined adds one axis to the programs so far.
func combined(programs []wrongProgram, axis string, choices map[string]values) []wrongProgram {
	added := make([]wrongProgram, settings.EmptyLength, len(programs)*len(choices))

	for _, program := range programs {
		for _, name := range slices.Sorted(maps.Keys(choices)) {
			next := wrongProgram{names: maps.Clone(program.names), values: maps.Clone(program.values)}
			next.names[axis] = name
			maps.Copy(next.values, choices[name])
			added = append(added, next)
		}
	}

	return added
}

// programs are all programs of a family.
func (own *family) programs() []wrongProgram {
	programs := []wrongProgram{{names: names{}, values: values{}}}
	for _, axis := range slices.Sorted(maps.Keys(own.Axes)) {
		programs = combined(programs, axis, own.Axes[axis])
	}

	return slices.DeleteFunc(programs, func(program wrongProgram) bool { return program.names.isIn(own.Skip) })
}

// String is the name of a program.
func (own names) String() string {
	parts := make([]string, settings.EmptyLength, len(own))
	for _, axis := range slices.Sorted(maps.Keys(own)) {
		parts = append(parts, own[axis])
	}

	return strings.Join(parts, " ")
}

// isIn reports whether an entry of a list fits: each names values of some axes.
func (own names) isIn(list []names) bool {
	return slices.ContainsFunc(list, func(entry names) bool {
		for axis, name := range entry {
			if own[axis] != name {
				return false
			}
		}

		return true
	})
}

// twin are the values of the correct twin, and whether there is one.
func (own values) twin() (values, bool) {
	changed := maps.Clone(own)
	found := false

	for name, value := range own {
		if rest, isTwin := strings.CutPrefix(name, twinPrefix); isTwin {
			first := rest[:len("X")]
			changed[strings.ToLower(first)+strings.TrimPrefix(rest, first)] = value
			found = true
		}
	}

	return changed, found
}

// fill puts the values in the places of a text until none is left.
func (own values) fill(text string) string {
	for {
		next := place.ReplaceAllStringFunc(text, func(found string) string {
			if value, known := own[strings.Trim(found, "{}")]; known {
				return value
			}

			return found
		})
		if next == text {
			return text
		}

		text = next
	}
}

func writtenPrograms(test *testing.T) *written {
	test.Helper()

	text, readError := os.ReadFile(filepath.Join(
		testenvironment.RepositoryRoot(), "tests", "wrong-programs", "programs.json"))
	if readError != nil {
		test.Fatal(readError)
	}

	var programs written

	parseError := json.Unmarshal(text, &programs)
	if parseError != nil {
		test.Fatal(parseError)
	}

	return &programs
}

// messagesOf are the diagnostics of a program, without the one of the package
// whose code is not visible and without the warnings, which fail no build: those about
// its values, and those that say that nothing shows that it ends. The second ones would
// hide that the first are missing.
func (programs *written) messagesOf(test *testing.T, text string) programMessages {
	test.Helper()

	modules := []moduleFile{{name: mainModule, text: text}}
	if strings.Contains(text, `from "./shop"`) {
		modules = append(modules, moduleFile{name: "shop.ts", text: joinLines(programs.Shop)})
	}

	modules = append(modules, moduleFile{name: outsideModule, text: joinLines(programs.OutsideTypes)})

	return splitMessages(slices.DeleteFunc(projectMessages(test, modules), func(message string) bool {
		return strings.Contains(message, `import of "./outside"`) || strings.HasPrefix(message, awaitWarning)
	}))
}

// joinLines is a text written as its lines.
func joinLines(lines []string) string { return strings.Join(lines, "\n") }

// expectReported analyses the wrong program and its correct twin.
func (programs *written) expectReported(test *testing.T, own *family, program *wrongProgram) {
	test.Helper()

	text := joinLines(own.Text)

	wrong := program.values.fill(text)
	if messages := programs.messagesOf(test, wrong).values; (len(messages) == settings.EmptyLength) !=
		program.names.isIn(own.Silent) {
		test.Errorf("a wrong program, listed as silent: %t\n%s\n%s",
			program.names.isIn(own.Silent), wrong, joinLines(messages))
	}

	twin, found := program.values.twin()
	if !found {
		return
	}

	correct := twin.fill(text)
	messages := programs.messagesOf(test, correct)

	if (len(messages.values) > settings.EmptyLength) != program.names.isIn(own.Refused) {
		test.Errorf("a correct program, listed as refused: %t\n%s\n%s",
			program.names.isIn(own.Refused), correct, joinLines(messages.values))
	}

	if (len(messages.ends) > settings.EmptyLength) != program.names.isIn(own.Endless) {
		test.Errorf("a correct program, listed as one whose end is not proven: %t\n%s\n%s",
			program.names.isIn(own.Endless), correct, joinLines(messages.ends))
	}
}

// TestWrongProgramsAreReported verifies that no program of the families passes
// silently, and that the correct twin of each is accepted. The programs for which
// this does not hold are listed, and the lists are exact: what is repaired has to
// leave them.
func TestWrongProgramsAreReported(test *testing.T) {
	test.Parallel()

	programs := writtenPrograms(test)
	if len(programs.Families) == settings.EmptyLength {
		test.Fatal("no programs")
	}

	for name, own := range programs.Families {
		for _, program := range own.programs() {
			test.Run(name+" "+program.names.String(), func(test *testing.T) {
				test.Parallel()
				programs.expectReported(test, &own, &program)
			})
		}
	}
}
