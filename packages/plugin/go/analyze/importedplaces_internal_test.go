package analyze

import "testing"

// A place that no rule has judged has the zero value, and it is refused.
func TestAnUnknownPlaceIsRefused(test *testing.T) {
	test.Parallel()

	var place importedPlace

	if !place.isRefused() {
		test.Error("a place without a kind passes")
	}

	for kind, want := range map[placeKind]bool{
		unknownPlace: true, emptyPlace: false, installedPlace: false, analysedPlace: false, dataPlace: false,
		dataPlace + dataPlace: true,
	} {
		if place.kind = kind; place.isRefused() != want {
			test.Errorf("isRefused() of the kind %d is %t", kind, !want)
		}
	}

	place.kind, place.isNamed = emptyPlace, true
	if !place.isRefused() {
		test.Error("an empty place that a package.json names passes")
	}
}
