package analyze

import "testing"

// TestMatchesNoEmptyText verifies which patterns count as patterns that cannot
// match the empty text. "".split(pattern) gives [""] for each of the first kind
// in Node.js, and [] for the patterns marked as empty.
func TestMatchesNoEmptyText(test *testing.T) {
	test.Parallel()

	const (
		needsText = true
		empty     = false
		unread    = false
	)

	cases := map[string]bool{
		`/,/u`:          needsText,
		`/\s+/u`:        needsText,
		`/\r?\n/u`:      needsText,
		`/\|/u`:         needsText,
		`/\s*[,;]\s*/u`: needsText,
		`/[^\]]/u`:      needsText,
		`/[]a]?b/`:      needsText,
		`/a??b/u`:       needsText,
		`/a(b|c)?/u`:    unread,
		`/x*/u`:         empty,
		`/x?/u`:         empty,
		`/a{0}/u`:       empty,
		`/a{2}/u`:       unread,
		`/a|/u`:         empty,
		`/\||/u`:        empty,
		`/(?:)/u`:       empty,
		`/^/u`:          empty,
		`/\b/u`:         unread,
		`/\B/u`:         empty,
		`/(?=)/u`:       empty,
		`/[\q{}]/v`:     empty,
		`/\u0041/u`:     unread,
	}
	for pattern, want := range cases {
		if got := matchesNoEmptyText(pattern); got != want {
			test.Errorf("%s: got %t, want %t", pattern, got, want)
		}
	}
}
