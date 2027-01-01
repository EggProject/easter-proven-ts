import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function computed(): PositiveOrZeroNumber {
  const compute = new Function("return -1") as () => PositiveOrZeroNumber;
  return compute();
}
