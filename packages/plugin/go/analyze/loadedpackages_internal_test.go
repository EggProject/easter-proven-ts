package analyze

import (
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// Above C:/work stands C:/, and the file system stops at a path that begins nowhere. The
// test runs on Linux, so only the names are those of Windows, and Linux looks for them in
// the working directory: that is a folder of the test, because a file of the repository
// must not decide the result.
func TestPackageFoldersEndAtTheRoot(test *testing.T) {
	test.Chdir(test.TempDir())

	analyzer := functionOf(test, "export function start(): number { return 1; }", "start").analyzer
	manifests := newPackageManifests(analyzer.program)

	if found := manifests.packageFolders(newImportedModule("C:/work/app", "shop")); len(found) != settings.EmptyLength {
		test.Errorf("no folder above the module has the package, and %q came back", found)
	}
}
