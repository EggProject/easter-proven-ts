package analyze

import "testing"

// TestNumberNames verifies that a name is the text of a number only when JavaScript
// writes the number that way, not when Go reads one in it.
func TestNumberNames(test *testing.T) {
	test.Parallel()

	for name, want := range map[string]bool{
		"0": true, "1": true, "-1": true, "1.5": true, "1e+21": true, "NaN": true, "Infinity": true, "-Infinity": true,
		"01": false, "1.0": false, "1e3": false, "0x10": false, "1_000": false, "-0": false, "": false, "1 2": false,
		"inf": false, "nan": false, "infinity": false, "price": false,
	} {
		if got := isNumberName(name); got != want {
			test.Errorf("isNumberName(%q) is %v", name, got)
		}
	}
}
