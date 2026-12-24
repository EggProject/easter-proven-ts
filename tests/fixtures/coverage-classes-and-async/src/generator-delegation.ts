import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

function* prices(): Generator<PositiveOrZeroNumber> {
  yield 1;
}
export function* all(): Generator<PositiveOrZeroNumber> {
  yield* prices();
}
