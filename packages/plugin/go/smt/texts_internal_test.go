package smt

import (
	"encoding/json"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/internal/testenvironment"
)

// TestWhiteSpaceMatchesNode compares the white space of trim with every code
// unit that node removes.
func TestWhiteSpaceMatchesNode(test *testing.T) {
	test.Parallel()
	testenvironment.Node(test)

	command := exec.CommandContext(test.Context(), "node", "-")
	command.Stdin = strings.NewReader(`const units = Array.from({ length: 65536 }, (_, unit) => unit);
console.log(JSON.stringify(units.filter((unit) => String.fromCharCode(unit).trim() === "")));`)

	output, nodeError := command.Output()
	if nodeError != nil {
		test.Fatal(nodeError)
	}

	var want, listed []rune

	decodeError := json.Unmarshal(output, &want)
	if decodeError != nil {
		test.Fatal(decodeError)
	}

	for _, units := range whiteSpace() {
		for unit := units.first; unit <= units.last; unit++ {
			listed = append(listed, unit)
		}
	}

	if !slices.Equal(listed, want) {
		test.Errorf("white space %U, node %U", listed, want)
	}
}
