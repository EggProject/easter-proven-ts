package analyze

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/internal/testenvironment"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/predicate"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// allMatches asks a regular expression for every match.
const allMatches = -1

// TestLibraryDefinitions compares the conditions that the plugin knows with those that the
// library declares, and asks that each can be read.
func TestLibraryDefinitions(test *testing.T) {
	test.Parallel()

	text, readError := fs.ReadFile(
		os.DirFS(filepath.Join(testenvironment.RepositoryRoot(), "packages", "types")), "index.d.ts",
	)
	if readError != nil {
		test.Fatal(readError)
	}

	declaration := regexp.MustCompile(`type (\w+) = (Contract<\s*\w+,\s*"[^"]*"\s*>);`)
	spaces := regexp.MustCompile(`\s+`)
	matches := declaration.FindAllString(string(text), allMatches)
	declared := make([]string, settings.EmptyLength, len(matches))

	for _, found := range matches {
		declared = append(declared, spaces.ReplaceAllString(found, ""))
	}

	slices.Sort(declared)

	definitions := libraryDefinitions()
	known := make([]string, settings.EmptyLength, len(definitions))

	for _, definition := range definitions {
		written := fmt.Sprintf("type %s = Contract<%s, %q>;", definition.name, definition.base, definition.condition)
		known = append(known, spaces.ReplaceAllString(written, ""))
	}

	if !slices.Equal(known, declared) {
		test.Errorf("the plugin knows\n%s\nand the library declares\n%s",
			strings.Join(known, "\n"), strings.Join(declared, "\n"))
	}

	for _, definition := range definitions {
		_, parseError := predicate.Parse(definition.condition, definition.base)
		if parseError != nil {
			test.Errorf("%s: %v", definition.name, parseError)
		}
	}
}
