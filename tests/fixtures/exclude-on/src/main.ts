import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
import { keep, scale } from "../vendor/fake-math";

// Guarded: proved even though scale() is not analysed.
export function guarded(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  const scaled = scale(value);
  return scaled >= 0 && scaled < Infinity ? scaled : 0;
}

// Unguarded: the result of an unanalysed call cannot be proven.
export function unguarded(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return scale(value);
}

type Item = { price: PositiveOrZeroNumber };

// The body of a function of an excluded package is not read: what it returns
// is unknown.
export function returnedFromExcluded(item: Item): unknown {
  return keep(item);
}

// The excluded package can store the object, so it is given away.
export function usedAfterwards(): number {
  const item: { price: number } = { price: 5 };
  keep(item);
  return item.price;
}
