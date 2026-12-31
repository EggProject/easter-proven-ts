package analyze

import (
	"strings"
	"testing"
)

// TestEveryChangeOfTheTreeRunsReactions verifies that the lists say of each function which changes the
// tree what it does with own elements, and that each function of these lists is one that the plugin
// follows.
func TestEveryChangeOfTheTreeRunsReactions(test *testing.T) {
	test.Parallel()

	ways, followed := reactingFunctions(), followedFunctions()

	for name := range ways {
		if _, isFollowed := followed[name]; !isFollowed {
			test.Errorf("%s runs reactions, and is in no list of the functions that end", name)
		}
	}

	for name, behaviour := range followed {
		if _, isKnown := ways[name]; !isKnown && behaviour.raises == insertsNodes {
			test.Errorf("%s puts nodes into the page, and no list says what it does with own elements", name)
		}
	}
}

// TestEveryFieldThatChangesTheTreeRunsReactions verifies the same for the fields.
func TestEveryFieldThatChangesTheTreeRunsReactions(test *testing.T) {
	test.Parallel()

	for name, fields := range fieldsOfPage() {
		if fields.raises != insertsNodes && fields.raises != changesText {
			continue
		}

		if _, member, _ := strings.Cut(name, memberSeparator); reactingFields()[member] == reactsNever {
			test.Errorf("%s changes the tree, and no list says what it does with own elements", name)
		}
	}
}
