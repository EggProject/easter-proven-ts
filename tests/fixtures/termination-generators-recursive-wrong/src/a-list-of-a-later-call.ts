import type { PositiveOrZeroInteger } from "@easter-proven-ts/types";

// CP200: the second call reads the list that the reader fills.
function* both(one: readonly number[], two: readonly number[], left: PositiveOrZeroInteger): Generator<number> { for (const value of one) { yield value; } if (left > 0) { yield* both(two, one, left - 1); } }
export function fills(one: readonly number[], two: number[]): number { let sum = 0; for (const value of both(one, two, 3)) { sum += value; two.push(value); } return sum; }
