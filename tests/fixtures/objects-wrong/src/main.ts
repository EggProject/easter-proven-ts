import type { NonEmptyString, PositiveOrZeroNumber, PositiveInteger } from "@easter-proven-ts/types";

// Each function breaks a field condition; z3 finds a counterexample.

type Item = { readonly sku: NonEmptyString; readonly price: PositiveOrZeroNumber; readonly quantity: PositiveInteger };

interface Line {
  readonly item: Item;
}

export class Counter {
  count: PositiveInteger;
  constructor(start: PositiveInteger) {
    this.count = start;
  }
}

function reset(counter: Counter): void {
  counter.count = 1;
}

export function priceMinusOne(item: Item): PositiveOrZeroNumber {
  return item.price - 1;
}

export function emptySku(price: PositiveOrZeroNumber): Item {
  return { sku: "", price, quantity: 1 };
}

export function lessQuantity(item: Item): Item {
  return { ...item, quantity: item.quantity - 1 };
}

export function storeLess(counter: Counter): void {
  counter.count = counter.count - 1;
}

export function readAfterCall(counter: Counter): PositiveInteger {
  if (counter.count > 1) {
    reset(counter);
    return counter.count - 1;
  }
  return 1;
}

export function nestedLiteral(item: Item): Line {
  return { item: { ...item, price: -1 } };
}
