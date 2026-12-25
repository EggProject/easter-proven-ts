import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
import { keep, scale } from "../vendor/fake-math";

// The package.json in vendor/fake-math has the name that "exclude" lists, but no link in node_modules leads there.
export function guarded(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  const scaled = scale(value);
  return scaled >= 0 && scaled < Infinity ? scaled : 0;
}

export function unguarded(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return scale(value);
}

type Item = { price: PositiveOrZeroNumber };

export function kept(item: Item): unknown {
  return keep(item);
}
