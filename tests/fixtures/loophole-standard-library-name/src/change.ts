import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
import type { ReadonlyArray } from "./lib.mine";

export function lengthened(
  values: ReadonlyArray<PositiveOrZeroNumber>,
  change: () => void,
): PositiveOrZeroNumber {
  const before: number = values.length;
  change();
  return values.length - before;
}
