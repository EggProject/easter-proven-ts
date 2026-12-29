import type { PositiveOrZeroInteger } from "@easter-proven-ts/types";
function* from(start: number): Generator<number, void> {
  yield start;
  yield* from(start + 1);
}
export function first(count: PositiveOrZeroInteger): number[] {
  return from(1).take(count).toArray();
}
