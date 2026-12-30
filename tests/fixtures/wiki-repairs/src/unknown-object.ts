import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Box<Value> {
  value: Value;
}

function emptyBox(): Box<number> {
  return { value: 0 };
}

export class Shelf {
  box: Box<number> = new WeakRef(emptyBox()).deref()!;
}

export function lower(shelf: Shelf): void {
  shelf.box.value = -1;
}

export function priceOf(box: Box<PositiveOrZeroNumber>): PositiveOrZeroNumber {
  return box.value;
}
