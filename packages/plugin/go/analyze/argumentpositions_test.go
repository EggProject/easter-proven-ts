package analyze_test

import "testing"

// argumentAtAPlaceWrongly are programs of TestArgumentReachesTheParameterAtItsPlace that are wrong.
const argumentAtAPlaceWrongly = `
=== behind a spread tuple
function put(a: number, b: PositiveOrZeroNumber): number {
  return b;
}
export function f(): number {
  const ns: [number] = [1];
  return put(...ns, -1);
}
=== in a rest parameter behind a spread tuple
function put(a: number, ...b: PositiveOrZeroNumber[]): number {
  return a;
}
export function f(): number {
  const x: [number] = [1];
  return put(...x, 1, -1);
}
=== behind a spread array literal
function put(a: number, b: PositiveOrZeroNumber): number {
  return b;
}
export function f(): number {
  return put(...[1], -1);
}
=== of a constructor
class P {
  constructor(a: number, b: PositiveOrZeroNumber) {
    if (a > b) {
      throw new Error("");
    }
  }
}
export function f(): P {
  const x: [number] = [1];
  return new P(...x, -1);
}
=== of a tag
function put(t: TemplateStringsArray, b: PositiveOrZeroNumber): number {
  return b;
}
export function f(): number {
  return put` + backtick + `${1}` + backtick + ` + put` + backtick + `${-1}` + backtick + `;
}
=== of a tag that changes it
function lower(texts: TemplateStringsArray, item: { price: number }): void {
  item.price = -1;
}
export function f(item: Item): PositiveOrZeroNumber {
  lower` + backtick + `${item}` + backtick + `;
  return 1;
}
`

// argumentAtAPlaceCorrectly are programs of TestArgumentReachesTheParameterAtItsPlace that are correct.
const argumentAtAPlaceCorrectly = `
=== a good value behind a spread array literal
function put(a: number, b: PositiveOrZeroNumber): number {
  return b;
}
export function f(): number {
  return put(...[-1], 1);
}
=== an object that a tag of another file gets
end not proven: for tag` + backtick + `${reader}` + backtick + ` in f
declare function tag(texts: TemplateStringsArray, given: unknown): void;
class Tagged {
  tagged(item: Item): number {
    return item.price;
  }
}
export function f(): PositiveOrZeroNumber {
  const reader = new Tagged();
  const item: Item = { price: 5 };
  tag` + backtick + `${reader}` + backtick + `;
  return item.price - 5;
}
`

// twoNamesWrongly are programs of TestTwoNamesOfOneObject that are wrong.
const twoNamesWrongly = `
=== both in a result
function twin(): { a: Item; b: Item } {
  const i: Item = { price: 1 };
  return { a: i, b: i };
}
export function f(): { s: Item; w: Plain } {
  const { a, b } = twin();
  return { s: a, w: b };
}
=== both assigned and in a result
function twin(): { a: Item; b: Item } {
  const i: Item = { price: 1 };
  return { a: i, b: i };
}
export function f(): { s: Item; w: Plain } {
  let a: Item;
  let b: Item;
  ({ a, b } = twin());
  return { s: a, w: b };
}
=== both passed to a function that returns both
function twin(): { a: Item; b: Item } {
  const i: Item = { price: 1 };
  return { a: i, b: i };
}
function both(s: Item, w: Plain): { s: Item; w: Plain } {
  return { s, w };
}
export function f(): { s: Item; w: Plain } {
  const { a, b } = twin();
  return both(a, b);
}
=== one name passed twice to a function that returns both
function both(s: Item, w: Plain): { s: Item; w: Plain } {
  return { s, w };
}
export function f(): { s: Item; w: Plain } {
  const a: Item = { price: 1 };
  return both(a, a);
}
=== both passed to a function that changes one
function twin(): { a: Item; b: Item } {
  const i: Item = { price: 1 };
  return { a: i, b: i };
}
function use(s: Item, w: Plain): PositiveOrZeroNumber {
  w.price = -1;
  return s.price;
}
export function f(): PositiveOrZeroNumber {
  const { a, b } = twin();
  return use(a, b);
}
`

// twoNamesCorrectly are programs of TestTwoNamesOfOneObject that are correct.
const twoNamesCorrectly = `
=== one type for both
function both(s: Item, w: Item): { s: Item; w: Item } {
  return { s, w };
}
export function f(): { s: Item; w: Item } {
  const a: Item = { price: 1 };
  return both(a, a);
}
=== a function that returns one of them
function pick(s: Item, w: Plain): Plain {
  return s.price > w.price ? s : w;
}
export function f(): Plain {
  const a: Item = { price: 1 };
  return pick(a, a);
}
=== two objects
function twin(): { a: Item; b: Item } {
  return { a: { price: 1 }, b: { price: 2 } };
}
export function f(): { s: Item; w: Item } {
  const { a, b } = twin();
  return { s: a, w: b };
}
export function g(): Item[] {
  const { a, b } = twin();
  return [a, b];
}
export function h(): PositiveOrZeroNumber {
  const { a, b } = twin();
  a.price = 3;
  return b.price;
}
`

// TestArgumentReachesTheParameterAtItsPlace verifies that an argument behind a spread one, and
// a value in a tagged template, is checked against the parameter that gets it.
func TestArgumentReachesTheParameterAtItsPlace(test *testing.T) {
	test.Parallel()
	expectReported(test, argumentAtAPlaceWrongly)
	expectAccepted(test, argumentAtAPlaceCorrectly)
}

// TestTwoNamesOfOneObject verifies that two names a function gave to one object
// count as one object where a value holds both, and where both are passed on.
func TestTwoNamesOfOneObject(test *testing.T) {
	test.Parallel()
	expectReported(test, twoNamesWrongly)
	expectAccepted(test, twoNamesCorrectly)
}
