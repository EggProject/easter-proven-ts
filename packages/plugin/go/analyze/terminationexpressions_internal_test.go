package analyze

import "testing"

// TestAlwaysMoves lists regular expressions whose every match has a letter, and ones
// that can match the empty text, that have no flag which moves lastIndex, or whose
// source is read differently without the flag u.
func TestAlwaysMoves(t *testing.T) {
	t.Parallel()

	for literal, expected := range map[string]bool{
		`/a/g`: true, `/a/y`: true, `/a/`: false, `/a/u`: false, `/[a-z]+/gu`: true, `/[a-z]*/gu`: false,
		`/a|b/g`: true, `/a|/g`: false, `/a|b?/g`: false, `/a?b/g`: true, `/a*?/g`: false, `/a+?/g`: true,
		`/(?:a|b)+/g`: true, `/(?:a|b*)+/g`: false, `/(a){0,3}/g`: false, `/(a){00}/g`: false, `/a{1,}/g`: true,
		`/a{,3}/g`: true, `/^$/g`: false, `/\b/g`: false, `/\ba/g`: true, `/(?=a)/g`: false, `/(?!a)b/g`: true,
		`/(?<=a)/g`: false, `/(?<!a)/g`: false, `/(?<name>a)/g`: true, `/(?<name>a?)\k<name>/g`: false,
		`/\k<||>a/g`: false, `/\k||>a/g`: false, `/(a)|\1/g`: false, `/\01*/g`: false, `/\0/g`: true,
		`/\x61/g`: true, `/\x61*/g`: false, `/\u0061?/g`: false, `/\u{0}/g`: false, `/\u{61}/g`: true,
		`/\u{61}/gu`: true, `/\u{61}*/gu`: false, `/\uD83D\uDE00*/gu`: false, `/\p{L}/gu`: true, `/\p{L}*/gu`: false,
		`/\p{L}*/g`: false, `/[\q{ab|}]/gv`: false, `/[[a-z]--[aeiou]]/gv`: true, `/[[a-z]--[aeiou]]*/gv`: false,
		`/[[]*/g`: false, `/[/]/g`: true, `/[\]]*/g`: false, `/(?i:a)/g`: true, `/(?i-s:a?)/g`: false,
		`/\cA/g`: true, `/\cA*/g`: false, `/\c/g`: true, `/\c1*/g`: true,
		`//g`: false, `/(?:)/g`: false, `/./g`: true, `/😀*/g`: false, `/😀/gu`: true,
		`/\"[a-z]+\"/g`: true, `/\"*/g`: false, `/\'?/g`: false, `/\q/g`: true, `/\q{0}/g`: false,
		`/\u0061\u0062*/gu`: true, `/\ud83d\u0061*/gu`: true, `/\ude00\ud83d*/gu`: true, `/\ud83d\ude00*/gu`: false,
		`/\ud83d\u{de00}*/gu`: true, `/\uD83D\uDE00\u0061*/gu`: true, `/\u0061*\u0062*/gu`: false,
		`/\ud83d\ude00/gu`: true, `/\ud83d*/gu`: false, `/\ud83d/gu`: true, `/\ud83d\/gu`: false,
	} {
		if got := alwaysMoves(literal); got != expected {
			t.Errorf("alwaysMoves(%s) = %t, want %t", literal, got, expected)
		}
	}
}
