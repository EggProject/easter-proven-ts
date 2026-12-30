import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Box<Value> {
  value: Value;
}

function pricedBox(): Box<PositiveOrZeroNumber> {
  return { value: 0 };
}

export class Shelf {
  box = new WeakRef(pricedBox()).deref()!;
}

export function raise(shelf: Shelf): void {
  shelf.box.value = 2;
}

export function priceOf(box: Box<PositiveOrZeroNumber>): PositiveOrZeroNumber {
  return box.value;
}
