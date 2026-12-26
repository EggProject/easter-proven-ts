package analyze

import (
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// Above C:/work stands C:/, and the file system stops at a path that begins nowhere. The
// test runs on Linux, so only the names are those of Windows.
func TestPackageFoldersEndAtTheRoot(test *testing.T) {
	test.Parallel()

	analyzer := functionOf(test, "export function start(): number { return 1; }", "start").analyzer
	manifests := newPackageManifests(analyzer.program)

	if found := manifests.packageFolders(newImportedModule("C:/work/app", "shop")); len(found) != settings.EmptyLength {
		test.Errorf("no folder above the module has the package, and %q came back", found)
	}
}
