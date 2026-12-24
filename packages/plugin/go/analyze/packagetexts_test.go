package analyze_test

import "testing"

// These tests hold which files of a package checkEncodings and checkFieldNames
// look into. A fixture cannot hold them: it has no node_modules, and the name in
// a package.json excludes nothing.

const (
	typesFile      = "/index.d.ts"
	sourceFile     = "/index.ts"
	latinComment   = "// caf\xe9\nexport type Mark = \"mark\";\n"
	latinLiteral   = "export type Mark = \"caf\xe9\";\n"
	twoSpellings   = "export interface Mark { \"\\uD83D\\\n\\uDE01\": number; \"\\u{1F601}\": number }\n"
	byteReport     = "the byte 0xe9 is not valid UTF-8"
	spellingReport = "the program also writes this name as \U0001f601"
)

// packageWith returns a project that uses the package shop, whose folder holds
// one file.
func packageWith(folder, file, text string) temporaryProject {
	project := temporaryProject{
		files: map[string]string{
			folder + "/" + projectManifest: "{ \"name\": \"shop\", \"types\": \"." + file + "\" }",
			folder + file:                  text,
			mainFile:                       "import type { Mark } from \"shop\";\nexport type Kept = Mark;\n",
		},
		links:   nil,
		options: nil,
		roots:   []string{mainFile},
		exclude: nil,
	}
	if folder != installedShop {
		project.links = map[string]string{installedShop: folder}
	}

	return project
}

func TestTextOfAPackage(test *testing.T) {
	test.Parallel()

	for name, one := range map[string]struct {
		folder string
		file   string
		text   string
		want   []string
	}{
		"a literal":                    {installedShop, typesFile, latinLiteral, []string{byteReport}},
		"a comment":                    {installedShop, typesFile, latinComment, nil},
		"two spellings":                {installedShop, typesFile, twoSpellings, []string{spellingReport}},
		"a comment in a source":        {installedShop, sourceFile, latinComment, []string{byteReport}},
		"a literal of a workspace":     {shopPackage, typesFile, latinLiteral, []string{byteReport}},
		"two spellings of a workspace": {shopPackage, typesFile, twoSpellings, []string{spellingReport}},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			project := packageWith(one.folder, one.file, one.text)
			expectMessages(test, analyzeProject(test, project), one.want...)

			project.exclude = []string{shopPackage}
			expectMessages(test, analyzeProject(test, project))
		})
	}
}

// JavaScript in node_modules that the project names by a path, or that a link
// leads to, is a file of the project, so a comment counts too.
func TestTextOfJavaScriptInNodeModules(test *testing.T) {
	test.Parallel()

	const text = "// caf\xe9\nexport const count = 1;\n"

	named := map[string]string{
		shopInModules: text,
		mainFile:      "import { count } from \"" + pathOfInstalledShop + endOfImport + useOfCount,
	}
	imported := map[string]string{installedShop + indexInJavaScript: text, mainFile: importCount}
	linked := map[string]string{ownShopIndex: text, mainFile: importCount}

	for name, one := range map[string]struct {
		files map[string]string
		links map[string]string
		want  []string
	}{
		"named by a path": {files: named, links: nil, want: []string{byteReport}},
		"by a name":       {files: imported, links: nil, want: nil},
		"behind a link": {
			files: linked, links: map[string]string{installedShop: ownShop}, want: []string{byteReport},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			withAndWithoutLinkNames(test, temporaryProject{
				files: one.files, links: one.links, options: readJavaScript(checkedJavaScript()),
				roots: []string{mainFile}, exclude: nil,
			}, one.want...)
		})
	}
}

// The TypeScript source of a workspace package outside node_modules is a file
// of the project, also when "exclude" names the package.
func TestTextOfAnExcludedSource(test *testing.T) {
	test.Parallel()

	for text, report := range map[string]string{latinComment: byteReport, twoSpellings: spellingReport} {
		project := packageWith(shopPackage, sourceFile, text)
		project.exclude = []string{shopPackage}
		expectMessages(test, analyzeProject(test, project), report)
	}
}
