package analyze_test

import (
	"slices"
	"strings"
	"testing"
)

// endSign begins a line with the name of a loop, a call or a recursion of a program
// whose end is not proven.
const endSign = "end not proven: "

// awaitWarning begins the warning about a Promise that may never settle. It fails no
// build.
const awaitWarning = "[CP201]"

// isAboutTheEnd reports whether a message says that nothing shows that code ends.
func isAboutTheEnd(message string) bool {
	return strings.Contains(message, "] End not proven for") ||
		strings.Contains(message, "] Contract not proven for end of the ") ||
		strings.Contains(message, "] Contract violated: end of the ")
}

// programMessages are the messages of a program: those about its values and their
// holders, and those that say that nothing shows that it ends.
type programMessages struct{ values, ends []string }

// splitMessages gives the messages about the values and the holders of a program, and
// those about its end. A test of the first ones compares both, because one about the end
// alone would hide that the message that the program is about is missing.
func splitMessages(messages []string) programMessages {
	ends := slices.DeleteFunc(slices.Clone(messages), func(message string) bool { return !isAboutTheEnd(message) })

	return programMessages{values: slices.DeleteFunc(slices.Clone(messages), isAboutTheEnd), ends: ends}
}

// signedLines is a program without the lines with a sign at its start, and the texts of
// these lines.
type signedLines struct {
	program string
	texts   []string
}

// cutLines takes the lines with a sign from the start of a program.
func cutLines(source, sign string) signedLines {
	cut := signedLines{program: source, texts: nil}

	for strings.HasPrefix(cut.program, sign) {
		line, after, _ := strings.Cut(cut.program, lineEnd)
		cut.program, cut.texts = after, append(cut.texts, strings.TrimPrefix(line, sign))
	}

	return cut
}

// expectValuesAndEnds compares both kinds of messages of a program.
func expectValuesAndEnds(test *testing.T, messages, wantValues, wantEnds []string) {
	test.Helper()

	split := splitMessages(messages)
	expectMessages(test, split.values, wantValues...)
	expectMessages(test, split.ends, wantEnds...)
}

// packageEnd is the reason that nothing shows that a call of a package, or of a function
// without a body, ends (https://github.com/EggProject/easter-proven-ts/issues/47).
const packageEnd = "reason:      no analysis of the package shows that "

// analyzePackages gives the messages of a project apart from those that say that nothing shows
// that a call of a package ends. Every such call has one. The tests of what a package gives ask
// for the others, and the fixture termination-calls-package asks for this one.
func analyzePackages(test *testing.T, project temporaryProject) []string {
	test.Helper()

	return slices.DeleteFunc(analyzeProject(test, project), func(message string) bool {
		return isAboutTheEnd(message) && strings.Contains(message, packageEnd)
	})
}
