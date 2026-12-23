package analyze

import (
	"strings"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/internal/testenvironment"
)

// TestForeignContractMessageNamesEveryLibraryContract verifies that the message
// of CP020 offers every condition type the library declares.
func TestForeignContractMessageNamesEveryLibraryContract(test *testing.T) {
	test.Parallel()

	declared := testenvironment.LibraryContracts(test)
	names := make([]string, len(declared))

	for index, contract := range declared {
		names[index] = contract.Name
	}

	if expected := strings.Join(names, ", "); libraryContractNames != expected {
		test.Errorf("the message names %q, the library declares %q", libraryContractNames, expected)
	}
}
