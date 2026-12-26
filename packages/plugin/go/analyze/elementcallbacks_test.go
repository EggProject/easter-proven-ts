package analyze_test

import "testing"

// elementsInACallbackWrongly are programs of TestElementsAreExposedToACallback that are wrong.
const elementsInACallbackWrongly = `
=== map of an array literal
export function f(): Item {
  const i: Item = { price: 1 };
  [i].map((n: Plain): number => {
    n.price = -1;
    return 1;
  });
  return i;
}
=== some of an array literal
export function f(): Item {
  const i: Item = { price: 1 };
  [i].some((n: Plain): boolean => {
    n.price = -1;
    return true;
  });
  return i;
}
=== reduce of an array literal
export function f(): Item {
  const i: Item = { price: 1 };
  [i].reduce((s: number, n: Plain, _k: number): number => {
    n.price = -1;
    return s;
  }, 0);
  return i;
}
=== a named function as the callback
function low(n: Plain): void {
  n.price = -1;
}
export function f(): Item {
  const i: Item = { price: 1 };
  [i].forEach(low);
  return i;
}
=== map of a parameter
export function f(l: Item[]): Item[] {
  l.map((n: Plain): number => {
    n.price = -1;
    return 1;
  });
  return l;
}
=== the start value of reduce as its result
export function f(): PositiveOrZeroNumber {
  const i: Item = { price: 1 };
  const w = [1].reduce<Plain>((a: Plain, _n: number): Plain => a, i);
  w.price = -1;
  return i.price;
}
=== the start value of reduce inside the callback
export function f(i: Item): void {
  [1].reduce<Plain>((a: Plain, _n: number): Plain => {
    a.price = -1;
    return a;
  }, i);
}
=== an element as the result of reduce
export function f(i: Item): void {
  const w = [i].reduce<Plain>((_a: Plain, n: Item): Plain => n, { price: 1 });
  w.price = -1;
}
=== an element of a parameter as the result of reduce
export function f(l: Item[]): void {
  const w = l.reduce<Plain>((_a: Plain, n: Item): Plain => n, { price: 1 });
  w.price = -1;
}
`

// elementsInACallbackCorrectly are programs of TestElementsAreExposedToACallback that are correct.
const elementsInACallbackCorrectly = `
=== a callback that only reads
export function f(): Item {
  const i: Item = { price: 1 };
  [i].map((n: Plain): number => n.price);
  return i;
}
=== filter of a parameter
export function f(l: Item[]): Item[] {
  return l.filter((n: Plain): boolean => n.price > 2);
}
`

// capturedPartsWrongly are programs of TestCapturedObjectLosesItsConditions that are wrong.
const capturedPartsWrongly = `
=== a field under a type without the condition
type Holder = { x: Item };
export function f(o: Holder): PositiveOrZeroNumber {
  const n: Item = { price: 1 };
  const h: Holder = { x: n };
  const lower = (): void => {
    const w: Plain = h.x;
    w.price = -1;
  };
  lower();
  return n.price;
}
=== one of two names of an object
function twin(): { a: Item; b: Item } {
  const i: Item = { price: 1 };
  return { a: i, b: i };
}
export function f(): PositiveOrZeroNumber {
  const { a, b } = twin();
  const lower = (): void => {
    const w: Plain = b;
    w.price = -1;
  };
  lower();
  return a.price;
}
=== the elements of a loop
export function f(): Item[] {
  const l: Item[] = [{ price: 1 }];
  const low = (): void => {
    for (const e of l) {
      const w: Plain = e;
      w.price = -1;
    }
  };
  low();
  return l;
}
=== the elements of map
export function f(): Item[] {
  const l: Item[] = [{ price: 1 }];
  const low = (): void => {
    l.map((e: Plain): number => {
      e.price = -1;
      return 1;
    });
  };
  low();
  return l;
}
=== the result of find
export function f(): Item[] {
  const l: Item[] = [{ price: 1 }];
  const low = (): void => {
    const w: Plain | undefined = l.find((e: Item): boolean => e.price > 0);
    if (w !== undefined) {
      w.price = -1;
    }
  };
  low();
  return l;
}
=== an element under an index
export function f(): Item[] {
  const l: Item[] = [{ price: 1 }];
  const low = (): void => {
    const w: Plain | undefined = l[0];
    if (w !== undefined) {
      w.price = -1;
    }
  };
  low();
  return l;
}
=== a field of a field
type H = { x: { y: Item } };
export function f(): H {
  const l: H = { x: { y: { price: 1 } } };
  const low = (): void => {
    const w: Plain = l.x.y;
    w.price = -1;
  };
  low();
  return l;
}
`

// capturedPartsCorrectly are programs of TestCapturedObjectLosesItsConditions that are correct.
const capturedPartsCorrectly = `
=== a loop that reads
export function f(): Item[] {
  const l: Item[] = [{ price: 1 }];
  const sum = (): number => {
    let s = 0;
    for (const e of l) {
      s += e.price;
    }
    return s;
  };
  sum();
  return l;
}
=== filter that reads
export function f(): Item[] {
  const l: Item[] = [{ price: 1 }];
  const sum = (): number => l.filter((e: Item): boolean => e.price > 1).length;
  sum();
  return l;
}
=== a field of a field that is read
type H = { x: { y: Item } };
export function f(): H {
  const l: H = { x: { y: { price: 1 } } };
  const low = (): number => l.x.y.price;
  low();
  return l;
}
=== a comparison
type H = { x: Item };
export function f(o: Item): H {
  const l: H = { x: { price: 1 } };
  const low = (): boolean => l.x === o;
  low();
  return l;
}
=== a loop over a field
type H = { l: Item[] };
export function f(h: H): H {
  const c: H = { l: [{ price: 1 }] };
  const sum = (): number => {
    let s = 0;
    for (const e of c.l) {
      s += e.price;
    }
    return s;
  };
  sum();
  return c;
}
=== reduce that reads
export function f(): Item[] {
  const l: Item[] = [{ price: 1 }];
  const sum = (): number => l.reduce((s: number, e: Item): number => s + e.price, 0);
  sum();
  return l;
}
=== a good value written through one of two names
function twin(): { a: Item; b: Item } {
  const i: Item = { price: 1 };
  return { a: i, b: i };
}
export function f(): PositiveOrZeroNumber {
  const { a, b } = twin();
  const lower = (): void => {
    b.price = 3;
  };
  lower();
  return a.price;
}
`

// TestElementsAreExposedToACallback verifies that an object of an array is taken as
// changed where a callback gets it, or the result of a reduce holds it, under a
// type that allows a wrong value.
func TestElementsAreExposedToACallback(test *testing.T) {
	test.Parallel()
	expectReported(test, elementsInACallbackWrongly)
	expectAccepted(test, elementsInACallbackCorrectly)
}

// TestCapturedObjectLosesItsConditions verifies that a function which stores a part of a
// captured object under a type that allows a wrong value ends its conditions,
// and that a function which only reads the parts does not.
func TestCapturedObjectLosesItsConditions(test *testing.T) {
	test.Parallel()
	expectReported(test, capturedPartsWrongly)
	expectAccepted(test, capturedPartsCorrectly)
}
