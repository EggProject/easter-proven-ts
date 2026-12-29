import type { PositiveOrZeroInteger } from "@easter-proven-ts/types";

// Endless for every call, also without a parameter.
export function withoutParameters(): number {
  return withoutParameters();
}

export function withThis(this: void, count: number): number {
  return withThis(count);
}

// This one ends. Its second call is never reached, which the result of the first one shows. The
// prover knows only the type of the result, so it has no counterexample.
export function neverReached(count: PositiveOrZeroInteger): number {
  if (count === 0) {
    return 0;
  }
  const result = neverReached(count - 1);
  return result > 5 ? neverReached(count) : 0;
}
