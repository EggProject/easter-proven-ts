package analyze_test

import (
	"maps"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// A project keeps its "module" setting when it begins to use the library: each
// kind of source finds declarations and JavaScript of its own kind, so that
// neither TS1479 nor TS1541 refuses the import.
func TestLibraryInEveryKindOfModule(test *testing.T) {
	test.Parallel()

	const (
		moduleOfECMAScript = "esnext"
		importOfTypes      = "import type { PositiveNumber } from \"" + settings.LibraryPackage + endOfImport +
			"export type Price = PositiveNumber;\n"
		required = "import library = require(\"" + settings.LibraryPackage + "\");\n"
		called   = required + "export const start = (): Promise<never> => " +
			"library.runForever(async (): Promise<void> => { " +
			"await new Promise<void>((resolve: () => void): void => { setTimeout(resolve, 1); }); });\n"
		taken = required + "export const start = library.runForever;\n"
	)

	projects := map[string]*replacedModule{}

	for _, module := range []string{
		"commonjs", "node16", "node18", "node20", moduleOfNode, moduleOfECMAScript, keptAsWritten,
	} {
		inModule := func(main string) *replacedModule {
			return replacementIn("", main).withOption(moduleOption, module)
		}

		projects[module+", only types"] = inModule(importOfTypes)
		projects[module+", runForever"] = inModule(importOfTheLibrary)
		projects[module+", an ES module"] = inModule(importOfTypes+importOfTheLibrary).
			withFile(projectManifest, "{ \"type\": \"module\" }")

		// TS1202 refuses "import x = require()" in the output of ES modules.
		if module != moduleOfECMAScript {
			projects[module+", require()"] = replacementIn("", importOfTypes+called, "goes on after this await").
				withOption(moduleOption, module)
			projects[module+", require() and the function as a value"] = replacementIn("", importOfTypes+taken,
				"runForever is used as a value here").withOption(moduleOption, module)
		}
	}

	checkReplacements(test, projects)
}

// pnpm keeps each package in a folder of its own and links it into the folder
// node_modules of whoever asks for it.
func TestLibraryThatIsLinkedIntoAWorkspace(test *testing.T) {
	test.Parallel()

	const (
		store       = "node_modules/.pnpm/library/node_modules/" + settings.LibraryPackage + "/"
		application = "packages/app/"
	)

	for name, one := range map[string]struct {
		changed   map[string]string
		want      []string
		preserved bool
	}{
		"links followed": {changed: nil, want: nil, preserved: false},
		"links kept":     {changed: nil, want: nil, preserved: true},
		"links followed to another index.js": {
			changed: map[string]string{store + libraryScript: fakeJavaScript},
			want:    []string{libraryScript + notOfTheLibrary}, preserved: false,
		},
		"links kept to another index.mjs": {
			changed: map[string]string{store + libraryModule: fakeJavaScript},
			want:    []string{libraryModule + notOfTheLibrary}, preserved: true,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			files := copyOfLibrary(test, store)
			maps.Copy(files, one.changed)
			files[application+mainFile] = importOfTheLibrary
			files[application+projectManifest] = "{ \"name\": \"app\" }"

			expectMessages(test, analyzeProject(test, temporaryProject{
				files: files, links: map[string]string{application + "node_modules/" + settings.LibraryPackage: store},
				options: map[string]any{"preserveSymlinks": one.preserved, outputOption: application + outputFolder},
				roots:   []string{application + mainFile}, exclude: nil,
			}), one.want...)
		})
	}
}
