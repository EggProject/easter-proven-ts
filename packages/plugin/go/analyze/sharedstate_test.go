package analyze_test

import "testing"

// TestAnObjectStoredTwiceIsReported verifies that the holders of a container are
// known in every copy of the state: an object that a list keeps is not changed
// through another name, also where the list has got other objects in between, on
// one path of a condition or through another name of the list.
func TestAnObjectStoredTwiceIsReported(test *testing.T) {
	test.Parallel()
	expectReported(test, storedTwice)
}

// storedTwice are programs with a name through which a stored object changes.
const storedTwice = `
=== stored in two lists that change it
const first: Item[] = [];
const second: Plain[] = [];
export function run(price: PositiveOrZeroNumber): void {
  const item: Item = { price };
  first.push(item);
  second.push(item);
}
export function broken(): void { for (const plain of second) { plain.price = -1; } }
=== stored after many others
export function run(price: PositiveOrZeroNumber): PositiveOrZeroNumber {
  const list: Plain[] = [];
  list.push({ price: 1 });
  list.push({ price: 2 });
  const item: Item = { price };
  list.push(item);
  list.push({ price: 3 });
  for (const plain of list) { plain.price = -1; }
  return item.price;
}
=== stored on one path
export function run(flag: boolean, price: PositiveOrZeroNumber): PositiveOrZeroNumber {
  const list: Plain[] = [];
  const item: Item = { price };
  if (flag) { list.push(item); } else { list.push({ price: 1 }); }
  for (const plain of list) { plain.price = -1; }
  return item.price;
}
=== stored through another name of the list
export function run(price: PositiveOrZeroNumber): PositiveOrZeroNumber {
  const list: Plain[] = [];
  const other = list;
  const item: Item = { price };
  other.push(item);
  for (const plain of list) { plain.price = -1; }
  return item.price;
}
=== stored in a member of an object
interface Shelf { plains: Plain[] }
export function run(price: PositiveOrZeroNumber): PositiveOrZeroNumber {
  const shelf: Shelf = { plains: [] };
  const item: Item = { price };
  shelf.plains.push(item);
  shelf.plains.push({ price: 1 });
  for (const plain of shelf.plains) { plain.price = -1; }
  return item.price;
}
=== stored in two members
interface Pair { first: Item; second: Plain }
export function run(price: PositiveOrZeroNumber): PositiveOrZeroNumber {
  const item: Item = { price };
  const pair: Pair = { first: item, second: item };
  pair.second.price = -1;
  return pair.first.price;
}
=== given away on one path of two
let kept: Item = { price: 1 };
export function run(flag: boolean, price: PositiveOrZeroNumber): PositiveOrZeroNumber {
  const item: Item = { price };
  const other: Item = { price };
  if (flag) { kept = item; } else { kept = other; }
  item.price = 2;
  return other.price;
}
export function reset(): void { kept.price = 1; }
`

// TestAWriteOfACircleOfFunctionsIsReported verifies that a variable of the module
// is known to change in a call when any function of a circle writes it, however
// far away it is.
func TestAWriteOfACircleOfFunctionsIsReported(test *testing.T) {
	test.Parallel()
	expectReported(test, `
=== written by the last function of a circle
let limit = 1;
function first(depth: number): void { if (depth > 0) { second(depth - 1); } }
function second(depth: number): void { if (depth > 1) { third(depth - 1); } }
function third(depth: number): void { limit = -1; first(depth); }
export function run(depth: number): PositiveOrZeroNumber {
  if (limit < 0) { return 0; }
  first(depth);
  return limit;
}
=== written by a function that a circle calls
let limit = 1;
function write(): void { limit = -1; }
function first(depth: number): void { if (depth > 0) { second(depth - 1); } }
function second(depth: number): void { write(); first(depth); }
export function run(depth: number): PositiveOrZeroNumber {
  if (limit < 0) { return 0; }
  first(depth);
  return limit;
}
=== written by a second circle
let limit = 1;
function first(depth: number): void { if (depth > 0) { second(depth - 1); } }
function second(depth: number): void { third(depth); first(depth); }
function third(depth: number): void { if (depth > 0) { fourth(depth - 1); } }
function fourth(depth: number): void { limit = -1; third(depth); }
export function run(depth: number): PositiveOrZeroNumber {
  if (limit < 0) { return 0; }
  first(depth);
  return limit;
}
=== an object changed by the last function of a circle
const plain: Plain = { price: 1 };
function first(depth: number): void { if (depth > 0) { second(depth - 1); } }
function second(depth: number): void { plain.price = -1; first(depth); }
export function run(depth: number): PositiveOrZeroNumber {
  if (plain.price < 0) { return 0; }
  first(depth);
  return plain.price;
}
=== an object a circle changes while the call that started goes on
const plain: Plain = { price: 1 };
async function first(depth: number): Promise<void> { await null; if (depth > 0) { await second(depth - 1); } }
async function second(depth: number): Promise<void> { plain.price = -1; await first(depth); }
export async function run(depth: number, wait: () => Promise<void>): Promise<PositiveOrZeroNumber> {
  const started = first(depth);
  plain.price = 1;
  await wait();
  const price = plain.price;
  await started;
  return price;
}
`)
}

// TestACircleOfFunctionsKeepsTheFactsOfItsCaller verifies the other direction: a
// circle that writes variables of the module leaves what is known about an object
// of its caller.
func TestACircleOfFunctionsKeepsTheFactsOfItsCaller(test *testing.T) {
	test.Parallel()
	expectAccepted(test, `
=== an object of the caller
let other = 1;
const plain: Plain = { price: 1 };
function first(depth: PositiveOrZeroInteger): void { if (depth > 0) { second(depth - 1); } }
function second(depth: PositiveOrZeroInteger): void { other = depth; plain.price = other; first(depth); }
export function run(depth: PositiveOrZeroInteger, price: PositiveOrZeroNumber): PositiveOrZeroNumber {
  const item: Item = { price };
  first(depth);
  return item.price;
}
`)
}
