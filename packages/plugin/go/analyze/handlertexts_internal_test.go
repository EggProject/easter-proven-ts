package analyze

import "testing"

// TestATextCanHoldAListener verifies which texts give an element a listener, also where the program
// calculates a part of the name of its attribute, and which texts only look alike.
func TestATextCanHoldAListener(test *testing.T) {
	test.Parallel()

	const ending = "=run()>"

	every, loading := listenersInTexts(), loadListenersInTexts()

	for text, isListener := range map[string]bool{
		`<iframe onload="run()">`:                    true,
		`onclick=run()`:                              true,
		"<iframe on" + textGap + ending:              true,
		"<iframe " + textGap + ending:                false,
		"<iframe o" + textGap + `="run()">`:          true,
		"<iframe title='a' on" + textGap:             true,
		`<p title="based on ` + textGap + `">`:       false,
		"<p>based on " + textGap + "</p>":            false,
		`<option ` + textGap + `>a</option>`:         false,
		`<a class="` + textGap + `" href="/a">b</a>`: false,
		`<p>on = off</p>`:                            false,
	} {
		if every.holds(text) != isListener {
			test.Errorf("%q holds a listener: %t", text, !isListener)
		}
	}

	if loading.holds("<img on" + textGap + ending) {
		test.Error("a picture raises load in a later task")
	}

	if !loading.holds("<iframe on" + textGap + ending) {
		test.Error("a frame raises load at once")
	}
}

// TestANameInAnotherTextGivesAListener verifies that a calculated name of an attribute counts when a text
// of the program is the name of a listener.
func TestANameInAnotherTextGivesAListener(test *testing.T) {
	test.Parallel()

	const nameless = `export function f(name: string): string { return "<iframe " + name + "=run()>"; }`

	for source, isListener := range map[string]bool{
		nameless:                        false,
		nameless + ` f("onload");`:      true,
		nameless + ` f("online");`:      false,
		`export const name = "onload";`: false,
	} {
		if loadListenersInTexts().areIn(loaded(test, source)) != isListener {
			test.Errorf("%s gives a listener: %t", source, !isListener)
		}
	}
}
