package analyze

import (
	"net/url"
	"path"
	"slices"
	"strings"
	"unicode"

	shimtspath "github.com/microsoft/typescript-go/shim/tspath"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// Two programs can read one name in two ways: in an ES module Node.js decodes
// %2e, reads a \ as a / and drops a tab, and a bundler runs a loader before a !.
// This file says which names mean the same file for every program.

const (
	// plainPunctuation are the characters beside letters, marks, digits and spaces
	// that a name of a file can have. The URL Standard gives none of them another
	// meaning in a path (https://url.spec.whatwg.org/#path-state), webpack none in a
	// request (https://webpack.js.org/api/loaders/#thisresourcequery and
	// https://webpack.js.org/concepts/loaders/#inline), and Windows allows each in a
	// name (https://learn.microsoft.com/windows/win32/fileio/naming-a-file).
	plainPunctuation = "-_.~@+$&=,'()[]"
	// plainNames says it in a message.
	plainNames = "may have only letters, digits, the characters " + plainPunctuation +
		" and spaces, with no space at an end of a name and no dot at its end"
	// currentFolder and folderAbove are the segments of a path that name a folder by
	// its place.
	currentFolder = "."
	folderAbove   = ".."
	// jsonExtension is the one of a file that never runs.
	jsonExtension = ".json"
)

// isPlainPath reports whether every program reads a path in the same way: each of
// its segments has only plain characters. The URL Standard drops a space at an end
// of the text, Windows a space or a dot at the end of a name, and a web address
// has the name of a computer after a // at its start.
func isPlainPath(name string) bool {
	segments := strings.Split(name, separator)

	return !strings.HasPrefix(name, separator+separator) &&
		!slices.ContainsFunc(segments, func(segment string) bool {
			return segment != currentFolder && segment != folderAbove &&
				(strings.Trim(segment, settings.Space) != segment || strings.HasSuffix(segment, currentFolder) ||
					strings.ContainsFunc(segment, isSpecial))
		})
}

// isSpecial reports whether some program can read a character of a name in another
// way.
func isSpecial(character rune) bool {
	return !unicode.IsLetter(character) && !unicode.IsMark(character) && !unicode.IsDigit(character) &&
		!strings.ContainsRune(plainPunctuation+settings.Space, character)
}

// hasScheme reports whether a name is a web address, such as node:fs or npm:shop,
// so that no runner searches a folder for it.
func hasScheme(name string) bool {
	address, parseError := url.Parse(name)

	return parseError == nil && address.Scheme != ""
}

// isOutsideAddress reports whether a web address names a module that is no part of the
// project. Of any other address in a package.json nobody knows it.
func isOutsideAddress(name string) bool {
	return hasSchemeOf(name, settings.SchemesOfOutsideModules())
}

// holdsCode reports whether a web address names a file of the computer or holds code itself.
func holdsCode(name string) bool { return hasSchemeOf(name, settings.SchemesOfCode()) }

func hasSchemeOf(name string, schemes []string) bool {
	address, parseError := url.Parse(name)

	return parseError == nil && slices.Contains(schemes, address.Scheme)
}

// canBeScript reports whether a runner can take a file with this name for
// JavaScript: a script, or a file without an extension, which Node.js runs as one.
func canBeScript(name string) bool {
	return path.Ext(name) == "" || isScript(name)
}

// isScript reports whether a name is one of JavaScript or TypeScript. A file system
// can take patch.JS for patch.js.
func isScript(name string) bool {
	lower := strings.ToLower(name)

	return shimtspath.HasJSFileExtension(lower) || shimtspath.HasTSFileExtension(lower)
}
