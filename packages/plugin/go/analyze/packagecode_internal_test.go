package analyze

import (
	"os"
	"strings"
	"testing"

	"github.com/samchon/ttsc/packages/ttsc/driver"
)

// TestReasonOfCodeThatIsNotLoaded holds that the note about a package whose code cannot be
// loaded names every cause.
func TestReasonOfCodeThatIsNotLoaded(test *testing.T) {
	test.Parallel()

	const refused = "Unknown compiler option"

	var problem driver.Diagnostic

	problem.Message = refused

	reason := whyNotLoaded([]driver.Diagnostic{problem}, os.ErrPermission).reason
	for _, cause := range []string{refused, os.ErrPermission.Error()} {
		if !strings.Contains(reason, cause) {
			test.Errorf("the reason does not name %q: %q", cause, reason)
		}
	}
}
