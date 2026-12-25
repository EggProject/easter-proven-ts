package analyze

import (
	"strings"
	"testing"
	"unicode"
)

// charactersOfASCII is the number of the characters of ASCII.
const charactersOfASCII = unicode.MaxASCII + 1

// TestPlainCharacters holds the whole list, so that nobody adds a character that a
// program reads in another way without a look at this test.
func TestPlainCharacters(test *testing.T) {
	test.Parallel()

	var plain strings.Builder

	for character := range charactersOfASCII {
		if name := string(character); isPlainPath("a" + name + "b") {
			plain.WriteString(name)
		}
	}

	const want = " $&'()+,-./0123456789=@ABCDEFGHIJKLMNOPQRSTUVWXYZ[]_abcdefghijklmnopqrstuvwxyz~"
	if plain.String() != want {
		test.Errorf("the plain characters are %q, want %q", plain.String(), want)
	}
}

func TestPlainPaths(test *testing.T) {
	test.Parallel()

	for name, want := range map[string]bool{
		"./shop.data": true, "../../own/shop.data": true, "shop/": true, "/own/shop.data": true, "own//shop.data": true,
		"//own/shop.data": false, "./shop.data ": false, " ./shop.data": false, "./own /shop.data": false,
		"./shop.data.": false, "./own./shop.data": false, "...": false,
		// A soft hyphen, a sign that joins letters, a mark of the direction and a byte
		// that is not valid UTF-8 are no letters.
		"shop\u00ad.data": false, "shop\u200d.data": false, "shop\u202e.data": false, "shop\xff.data": false,
	} {
		if isPlainPath(name) != want {
			test.Errorf("isPlainPath(%q) is %t", name, !want)
		}
	}
}

func TestNamesWithAScheme(test *testing.T) {
	test.Parallel()

	for name, want := range map[string]bool{
		"node:fs/promises": true, "npm:shop@1": true, "https://shop.example/a": true,
		"shop": false, "./shop:1": false, "1shop:own/a": false, "sh\top:own/a": false,
	} {
		if hasScheme(name) != want {
			test.Errorf("hasScheme(%q) is %t", name, !want)
		}
	}
}
