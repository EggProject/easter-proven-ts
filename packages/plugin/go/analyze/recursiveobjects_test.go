package analyze_test

import "testing"

// TestObjectsOfRecursiveTypes gives an object of a recursive type to a parameter
// with another one. The analysis of it ends, and what the code knows about one
// object says nothing about those behind it.
func TestObjectsOfRecursiveTypes(test *testing.T) {
	test.Parallel()

	const types = `
interface Priced { readonly price: number; readonly next?: Priced; readonly others: readonly Priced[] }
interface Paid { readonly price: PositiveNumber; readonly next?: Paid; readonly others: readonly Paid[] }
declare function take(item: Paid): void;
declare function takeAll(items: readonly Paid[]): void;
function show(item: Priced): number { return item.price; }
`

	inside := []string{"next.price", "others[].price"}
	programs := map[string]reportedProgram{}

	for name, one := range map[string]reportedProgram{
		"the object itself":           {source: "take(item);", want: []string{"item.price"}},
		"an object whose price holds": {source: "if (item.price > 0 && item.price < 9) { take(item); }", want: inside},
		"an object whose next price holds too": {source: `
  const next = item.next;
  if (item.price > 0 && item.price < 9 && next !== undefined && next.price > 0 && next.price < 9) { take(item); }
`, want: []string{"next.next.price", "next.others[].price", "item.others[].price"}},
		"a copy whose price holds": {source: `
  const copy = { ...item };
  if (copy.price > 0 && copy.price < 9) { take(copy); }
`, want: inside},
		"an object after a copy whose price holds": {source: `
  const copy = { ...item };
  if (copy.price > 0 && copy.price < 9) { take(item); }
`, want: inside},
		"a price that a pattern takes": {source: `
  const { price } = item;
  if (price > 0 && price < 9) { take(item); }
`, want: inside},
		"a list whose prices hold": {source: `
  if (item.others.every((one: Priced): boolean => one.price > 0 && one.price < 9)) { takeAll(item.others); }
`, want: inside},
		"filtered objects": {source: `
  takeAll(item.others.filter((one: Priced): boolean => one.price > 0 && one.price < 9));
`, want: inside},
		"a found object": {source: `
  const found = item.others.find((one: Priced): boolean => one.price > 0 && one.price < 9);
  if (found !== undefined) { take(found); }
`, want: inside},
		"a literal around the object": {
			source: "take({ price: 1, next: item, others: [] });", want: []string{"next.price"},
		},
	} {
		programs[name] = reportedProgram{want: one.want, source: types + `
export function wrong(item: Priced): void { ` + one.source + ` }
`}
	}

	expectWrongPrograms(test, programs)
	expectCorrectPrograms(test, map[string]string{
		"an object of a type with more conditions": types + `
export function correct(item: Paid): void { show(item); take(item); }
`,
	})
}
