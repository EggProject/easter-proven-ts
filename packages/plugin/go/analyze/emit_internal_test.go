package analyze

import "testing"

// TestJavaScriptStringEscapesWhatAStringCannotHold verifies the text of a
// string literal the plugin writes. A lone surrogate is given in the three
// bytes TypeScript keeps it in, and a surrogate pair as its one character,
// which is how TypeScript reads two escapes that follow each other.
func TestJavaScriptStringEscapesWhatAStringCannotHold(test *testing.T) {
	test.Parallel()

	cases := map[string]string{
		"quote\"back\\slash":       `"quote\"back\\slash"`,
		"line\r\nbreak\u2028":      `"line\r\nbreak\u2028"`,
		"high\xed\xa0\x80end":      `"high\ud800end"`,
		"\xed\xbf\xbf\xed\xa0\x80": `"\udfff\ud800"`,
		"\U0001F600\ud7ff\ufffd":   "\"\U0001F600\ud7ff\ufffd\"",
	}
	for text, want := range cases {
		if written := javaScriptString(text); written != want {
			test.Errorf("%q: got %s, want %s", text, written, want)
		}
	}
}
