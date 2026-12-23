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

// An excluded package needs no Owned marker: a borrowed value may be passed
// to it, and what it returns is not tracked.
export function returnedFromExcluded(item: Item): unknown {
  return keep(item);
}
