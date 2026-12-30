package analyze

import (
	"slices"
	"testing"
)

// The tests run on Linux, so only the names are those of Windows.
func TestFoldersAboveEndAtTheRoot(test *testing.T) {
	test.Parallel()

	for folder, want := range map[string][]string{
		"/work/app":           {"/work/app", "/work", "/"},
		"C:/work/app":         {"C:/work/app", "C:/work", "C:/"},
		"//server/shared/app": {"//server/shared/app", "//server/shared", "//server/"},
	} {
		if got := slices.Collect(foldersAbove(folder)); !slices.Equal(got, want) {
			test.Errorf("the folders above %s are %q and have to be %q", folder, got, want)
		}
	}
}
