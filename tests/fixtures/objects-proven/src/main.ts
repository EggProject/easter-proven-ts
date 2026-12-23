import type { NonEmptyString, PositiveOrZeroNumber, Owned, PositiveInteger } from "@easter-proven-ts/types";

// Each function is proven only because the prover knows the conditions of
// object fields: a field read carries the condition of the field, and an
// object literal proves each of its fields.

type Item = { readonly sku: NonEmptyString; readonly price: PositiveOrZeroNumber; readonly quantity: PositiveInteger };

interface Line {
  readonly item: Item;
  readonly note?: NonEmptyString;
}

export class Counter {
  count: PositiveInteger;
  constructor(start: PositiveInteger) {
    this.count = start;
  }
}

function half(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return value / 2;
}

// A field read carries the condition of the field.
export function priceOf(item: Item): PositiveOrZeroNumber {
  return item.price;
}

// Nested fields too, and a readonly field read twice is the same value.
export function discountedPrice(line: Line): PositiveOrZeroNumber {
  return line.item.price > 5 ? line.item.price - 5 : 0;
}

// An object literal proves each field against the declared type.
export function single(sku: NonEmptyString, price: PositiveOrZeroNumber): Item {
  return { sku, price, quantity: 1 };
}

// Spread copies the fields; a field written after it replaces one.
export function halved(item: Item): Item {
  return { ...item, price: half(item.price) };
}

// A literal stored in a constant keeps its field values.
export function noted(item: Owned<Item>): Line {
  const line: Line = { item, note: item.sku };
  return line;
}

// Destructuring reads the fields.
export function halfPrice(item: Item): PositiveOrZeroNumber {
  const { price } = item;
  return price / 2;
}

// A function with an object return type gives the fields of its result their conditions.
export function halvedPrice(item: Item): PositiveOrZeroNumber {
  return halved(item).price;
}

// A mutable field read again without a write or a call in between is the same value, and a write is proven.
export function decrement(counter: Counter): void {
  counter.count = counter.count > 1 ? counter.count - 1 : 1;
}

// An optional field is its value or undefined.
export function noteOrSku(line: Line): NonEmptyString {
  return line.note === undefined ? line.item.sku : line.note;
}
