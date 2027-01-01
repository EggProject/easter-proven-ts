package analyze_test

import (
	"strings"
	"testing"
)

// writtenUnderAKeyWrongly are programs of TestWriteUnderAKeyKeepsEveryIndexSignature that are wrong.
const writtenUnderAKeyWrongly = `
=== an inherited index signature
interface Items {
  [name: string]: Item;
}
interface Shop extends Items {}
export function f(): Shop {
  const s: Shop = {};
  s["tea"] = { price: -1 };
  return s;
}
=== an interface that extends a Record
interface Shelf extends Record<string, Item> {}
export function f(): Shelf {
  const s: Shelf = {};
  s["tea"] = { price: -1 };
  return s;
}
=== a numeric name and a second index signature
interface N {
  [name: string]: Plain;
  [position: number]: Item;
}
export function f(): N {
  const s: N = {};
  s["1"] = { price: -1 };
  return s;
}
=== a number and a second index signature
interface N {
  [name: string]: Plain;
  [position: number]: Item;
}
export function f(k: number): N {
  const s: N = {};
  s[k] = { price: -1 };
  return s;
}
=== a name after a dot
interface N {
  [name: string]: Item;
}
export function f(): N {
  const s: N = {};
  s.tea = { price: -1 };
  return s;
}
=== a union of two such types
interface A {
  [name: string]: Item;
}
interface B {
  [name: string]: Item;
}
export function f(s: A | B): void {
  s.tea = { price: -1 };
}
=== an intersection with an index signature
interface A {
  [name: string]: Item;
}
export function f(s: A & { note?: Item }): void {
  s["tea"] = { price: -1 };
}
=== an intersection with a Record
export function f(s: Record<string, Item> & { note?: Item }): void {
  s["tea"] = { price: -1 };
}
=== a Record of two names
export function f(s: Record<"tea" | "milk", Item>): void {
  s.tea = { price: -1 };
}
=== a number and an inherited signature for numbers
interface A {
  [position: number]: Item;
}
interface B extends A {
  [name: string]: Plain;
}
export function f(s: B): void {
  s[1] = { price: -1 };
}
=== a name behind a signature for symbols
interface N {
  [k: symbol]: Plain;
  [name: string]: Item;
}
export function f(s: N): void {
  s["tea"] = { price: -1 };
}
=== a symbol and a signature for symbols
const mark: unique symbol = Symbol("m");
interface N {
  [name: string]: Plain;
  [k: symbol]: Item;
}
export function f(s: N): void {
  s[mark] = { price: -1 };
}
=== a name that a template signature is for
interface N {
  [name: string]: Plain;
  [k: ` + backtick + `good-${string}` + backtick + `]: Item;
}
export function f(s: N): void {
  s["good-tea"] = { price: -1 };
}
=== a name that the second of two template signatures is for
type N = {
  [k: ` + backtick + `loss-${string}` + backtick + `]: Plain;
  [k: ` + backtick + `good-${string}` + backtick + `]: Item;
};
export function f(s: N): void {
  s["good-tea"] = { price: -1 };
}
=== an element of a list that is one of two
interface N {
  [name: string]: Item;
}
export function f(s: N, lists: { items: Item[] } | { items: Plain[] }): void {
  s["tea"] = lists.items[0];
}
=== a negative number and a signature for numbers
interface N {
  [name: string]: Plain;
  [k: number]: Item;
}
export function f(s: N): void {
  s[-1] = { price: -1 };
}
=== a field of a type that refers to a derived one
interface Tree {
  child?: Leaf;
  price: PositiveOrZeroNumber;
}
interface Leaf extends Tree {
  name: string;
}
export function f(t: Tree): void {
  t.child = { name: "", price: -1 };
}
=== a result whose base refers to it
interface Tree {
  child?: Leaf;
  price: PositiveOrZeroNumber;
}
interface Leaf extends Tree {
  name: string;
}
function low(t: Tree): Leaf {
  return { name: "", price: -1 };
}
export function g(): Leaf {
  return { name: "", price: -1 };
}
=== a type that refers to itself through an alias
interface Tree {
  child?: Copy;
  price: PositiveOrZeroNumber;
}
type Copy = Tree;
export function f(t: Tree): void {
  t.child = { price: -1 };
}
export function g(): Copy {
  return { price: -1 };
}
`

// writtenUnderAKeyCorrectly are programs of TestWriteUnderAKeyKeepsEveryIndexSignature that are correct.
const writtenUnderAKeyCorrectly = `
=== a name that no template signature is for
interface N {
  [name: string]: Plain;
  [k: ` + backtick + `good-${string}` + backtick + `]: Item;
}
export function f(s: N): void {
  s["tea"] = { price: -1 };
  s["good-tea"] = { price: 1 };
}
=== a name that the second of two template signatures is for, without a condition
end not proven: for given() in f
end not proven: for s["loss-tea"] in f
end not proven: for s["good-tea"] in f
type N = {
  [k: ` + backtick + `good-${string}` + backtick + `]: Item;
  [k: ` + backtick + `loss-${string}` + backtick + `]: Plain;
};
declare function given(): N;
export function f(): void {
  const s = given();
  s["loss-tea"] = { price: -1 };
  s["good-tea"] = { price: 1 };
}
=== a value under a symbol
const mark: unique symbol = Symbol("m");
interface N {
  [name: string]: Item;
  [k: symbol]: Plain;
}
export function f(s: N): void {
  s[mark] = { price: -1 };
}
=== good values under an inherited index signature
interface Items {
  [name: string]: Item;
}
interface Shop extends Items {}
export function f(): Shop {
  const s: Shop = {};
  s["tea"] = { price: 1 };
  s.milk = { price: 2 };
  return s;
}
=== a value of the first index signature under a name
interface N {
  [name: string]: Plain;
  [position: number]: Item;
}
export function f(): N {
  const s: N = {};
  s["tea"] = { price: -1 };
  s.milk = { price: -1 };
  s[1] = { price: 1 };
  return s;
}
`

// lengthChangedWrongly are programs of TestLengthOfATupleIsKept that are wrong.
const lengthChangedWrongly = `
=== push
export function f(): number {
  const x: [number] = [1];
  x.push(-5);
  return x.length;
}
=== pop of a parameter
export function f(x: [PositiveOrZeroNumber]): void {
  x.pop();
}
=== push onto a parameter
export function f(x: [PositiveOrZeroNumber]): void {
  x.push(-1);
}
=== push before a spread argument
function put(a: number, b: PositiveOrZeroNumber, c: number): number {
  return b;
}
export function f(): number {
  const x: [number] = [1];
  x.push(-5);
  return put(...x, 1, 1);
}
`

// lengthChangedCorrectly are programs of TestLengthOfATupleIsKept that are correct.
const lengthChangedCorrectly = `
=== methods that keep the length
export function f(x: [number, number]): void {
  x.sort();
  x.reverse();
}
=== push onto a tuple without a fixed length
export function f(x: [number, ...number[]]): void {
  x.push(3);
}
`

// TestWriteUnderAKeyKeepsEveryIndexSignature verifies that a value written under a name or a
// number is checked against every index signature the type has, also an
// inherited one and the one of a Record, and that a type which refers to itself
// through a derived one keeps the fields of its base.
func TestWriteUnderAKeyKeepsEveryIndexSignature(test *testing.T) {
	test.Parallel()
	expectReported(test, writtenUnderAKeyWrongly)

	// The object itself is undecided, because a condition under an index signature
	// is not proven. The values written into it are.
	eachProgram(test, writtenUnderAKeyCorrectly, func(test *testing.T, messages, _ []string) {
		test.Helper()

		if reported := strings.Join(messages, lineEnd); strings.Contains(reported, "value assigned to") {
			test.Fatalf("want no diagnostic for a value that is written, got:\n%s", reported)
		}
	})
}

// TestLengthOfATupleIsKept verifies that a method that changes the number
// of elements is refused on a tuple of a fixed length, and no other method.
func TestLengthOfATupleIsKept(test *testing.T) {
	test.Parallel()
	expectReported(test, lengthChangedWrongly)
	expectAccepted(test, lengthChangedCorrectly)
}
