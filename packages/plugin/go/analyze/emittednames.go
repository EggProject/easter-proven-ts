package analyze

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strconv"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimscanner "github.com/microsoft/typescript-go/shim/scanner"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/diagnostic"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// bufferTypeName is the global with which the checks know a typed array.
const bufferTypeName = "ArrayBuffer"

// missingValue is undefined in a place where a variable can have that name.
const missingValue = "(void 0)"

// noLimit is Infinity in a place where a variable can have that name.
const noLimit = "1 / 0"

// generatedPrefix begins every name that the plugin writes into a file. The hash makes the
// names of two files different that a bundler or a script joins.
func generatedPrefix(fileName string) string {
	sum := sha256.Sum256([]byte(fileName))

	return settings.GeneratedNamePrefix + hex.EncodeToString(sum[:settings.GeneratedNameHashBytes]) + "_"
}

// editsOf are the edits of a file. None of its generated names is a name that the program
// writes anywhere: a function that stands in the checked code would hide the one that the
// check calls, and whoever writes that code can calculate the hash.
func (analyzer *Analyzer) editsOf(file *shimast.SourceFile, written []string) *fileEdits {
	edits := newFileEdits(file)

	for number := singleMember; slices.ContainsFunc(written, func(name string) bool {
		return strings.HasPrefix(name, edits.prefix)
	}); number++ {
		edits.prefix = generatedPrefix(string(file.FileName()) + settings.Space + strconv.Itoa(number))
	}

	analyzer.checkReachesGlobals(edits)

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

// checkReachesGlobals reports a module whose own declarations hide a global that the checks
// read and the object of all globals too: no name is left for it.
func (analyzer *Analyzer) checkReachesGlobals(edits *fileEdits) {
	if !edits.hides(globalObjectName) {
		return
	}

	for _, name := range []string{
		arrayTypeName, bufferTypeName, jsonObject, mapTypeName, objectTypeName, rangeErrorTypeName, symbolTypeName,
	} {
		if !edits.hides(name) {
			continue
		}

		declared := edits.file.AsNode().Locals().Get(name).Declarations()[settings.FirstElement]
		analyzer.reportUnproven(edits.file, declared, &diagnostic.UnprovenReport{
			Location:   analyzer.location(edits.file, declared),
			Function:   moduleTopLevel,
			Obligation: "global " + name,
			Condition:  "the checks of the emitted code can read it",
			Hypotheses: nil,
			Reason: "the module declares both " + name + " and " + globalObjectName +
				", so no name of the global is left",
			Candidate:  "",
			Suggestion: "give one of the two another name",
		})
	}
}

// hides reports whether a declaration of the module itself has a name.
func (edits *fileEdits) hides(name string) bool {
	locals := edits.file.AsNode().Locals()

	return locals != nil && locals.Get(name) != nil
}

// global is the text that reads a global in a helper, which stands in the module.
func (edits *fileEdits) global(name string) string {
	if edits.hides(name) {
		return globalObjectName + memberSeparator + name
	}

	return name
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
