import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function* prices(): Generator<number, PositiveOrZeroNumber> {
  yield 1;
  return 1;
}
