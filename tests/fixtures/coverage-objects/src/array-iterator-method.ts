import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function first(): PositiveOrZeroNumber {
  const outcome = [1][Symbol.iterator]().next();
  return outcome.done === true ? 0 : outcome.value;
}
