package analyze

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strconv"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimscanner "github.com/microsoft/typescript-go/shim/scanner"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// missingValue is undefined in a place where a variable can have that name.
const missingValue = "(void 0)"

// noLimit is Infinity in a place where a variable can have that name.
const noLimit = "1 / 0"

// generatedPrefix begins every name that the plugin writes into a file. The hash makes the
// names of two files different that a bundler or a script joins.
func generatedPrefix(naming string) string {
	sum := sha256.Sum256([]byte(naming))

	return settings.GeneratedNamePrefix + hex.EncodeToString(sum[:settings.GeneratedNameHashBytes]) + "_"
}

// namingText is what the names in a file are made from. The path in the project is the same in
// every folder. Two projects can have the same one, and files that are no modules share their
// names on a page, so the text tells them apart.
func (analyzer *Analyzer) namingText(file *shimast.SourceFile) string {
	return analyzer.relativeName(file) + newline + file.Text()
}

// editsOf are the edits of a file. None of its generated names is a name that the program
// writes anywhere: a function that stands in the checked code would hide the one that the
// check calls, and whoever writes that code can calculate the hash.
func (analyzer *Analyzer) editsOf(file *shimast.SourceFile, written []string) *fileEdits {
	edits := newFileEdits(analyzer, file)

	for number := singleMember; slices.ContainsFunc(written, func(name string) bool {
		return strings.HasPrefix(name, edits.prefix)
	}); number++ {
		edits.prefix = generatedPrefix(analyzer.namingText(file) + settings.Space + strconv.Itoa(number))
	}

	return edits
}

// namesLikeGenerated are the names in the project that begin as a generated one does. Only
// a file that has the beginning in its text, or writes a character by its number, can have one.
func (analyzer *Analyzer) namesLikeGenerated() []string {
	var names []string

	for _, file := range analyzer.program.SourceFiles() {
		text := file.Text()
		if !analyzer.isProjectFile(file) ||
			!strings.Contains(text, settings.GeneratedNamePrefix) && !strings.Contains(text, `\u`) {
			continue
		}

		names = append(names, generatedNamesIn(file.AsNode())...)
	}

	return names
}

// generatedNamesIn are the names in a node that begin as a generated one does.
func generatedNamesIn(node *shimast.Node) []string {
	var names []string

	node.ForEachChild(func(child *shimast.Node) bool {
		if child.Kind == shimast.KindIdentifier && strings.HasPrefix(child.Text(), settings.GeneratedNamePrefix) {
			names = append(names, child.Text())
		}

		names = append(names, generatedNamesIn(child)...)

		return false
	})

	return names
}

// hides reports whether a declaration of the module itself has a name.
func (edits *fileEdits) hides(name string) bool {
	locals := edits.file.AsNode().Locals()

	return locals != nil && locals.Get(name) != nil
}

// missing is the text of undefined in a helper.
func (edits *fileEdits) missing() string {
	if edits.hides(undefinedText) {
		return missingValue
	}

	return undefinedText
}

// apart puts a space in front of a text that would continue the word in front of its
// position: "return(1)" gets a call of a function behind "return".
func (edits *fileEdits) apart(position int, text string) string {
	source := edits.file.Text()
	if position == settings.EmptyLength || text == "" || !continuesWord(source[position-singleMember]) ||
		!continuesWord(text[settings.FirstElement]) {
		return text
	}

	return settings.Space + text
}

// continuesWord reports whether a byte can belong to a name, a keyword or a number.
func continuesWord(letter byte) bool {
	return letter >= firstByteOfLongCharacter || shimscanner.IsIdentifierPart(rune(letter))
}

// firstByteOfLongCharacter is the smallest byte of a character that has more than one.
const firstByteOfLongCharacter = 0x80
