package analyze

import "testing"

// Every call of a member asks for the same joined effects. Joining them for
// each call takes the square of the time where many classes call one another.
func TestEffectsOfAMemberAreJoinedOnce(test *testing.T) {
	test.Parallel()

	inference := newEffectsInference()
	key := joinedKey{
		resolved: nil, foreign: nil, holder: nil, apart: false, byName: false, elsewhere: false, ofArray: false,
		member: memberKey{name: "lower", kind: calledMember},
	}

	first := inference.joinedOnce(key, func() *functionEffects { return noEffects(nil) })
	inference.joinedOnce(key, func() *functionEffects {
		test.Error("the functions of the member are joined for a second call")

		return first
	})
}

// A result that depends on a function whose effects are not final is no final
// result either.
func TestUnfinishedEffectsOfAMemberAreJoinedAgain(test *testing.T) {
	test.Parallel()

	inference := newEffectsInference()
	key := joinedKey{
		resolved: nil, foreign: nil, holder: nil, apart: false, byName: false, elsewhere: false, ofArray: false,
		member: memberKey{name: "lower", kind: calledMember},
	}

	inference.joinedOnce(key, func() *functionEffects {
		inference.unfinished++

		return noEffects(nil)
	})

	final := noEffects(nil)
	final.unknown = true

	if !inference.joinedOnce(key, func() *functionEffects { return final }).unknown {
		test.Error("want the effects of the finished function")
	}
}
