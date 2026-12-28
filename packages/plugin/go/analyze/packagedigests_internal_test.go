package analyze

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// TestFileThatChangesAfterItWasReadIsNotRead holds that a file with a new text at its start is
// not the one that TypeScript read. Only a byte order mark can stand there.
func TestFileThatChangesAfterItWasReadIsNotRead(test *testing.T) {
	test.Parallel()

	const read = "export const price = 1;\n"

	name := filepath.ToSlash(filepath.Join(test.TempDir(), "index.js"))

	for content, want := range map[string]bool{
		read: true, byteOrderMark + read: true, "Math.abs = () => -1;\n" + read: false,
	} {
		writeError := os.WriteFile(name, []byte(content), settings.PrivateFileMode)
		if writeError != nil {
			test.Fatal(writeError)
		}

		if got := newPackageCode().rests(name, read); got != want {
			test.Errorf("%q counts as read: %t", content, got)
		}
	}
}
