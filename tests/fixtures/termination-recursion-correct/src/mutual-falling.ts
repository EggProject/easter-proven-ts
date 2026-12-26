import type { PositiveOrZeroInteger } from "@easter-proven-ts/types";
export function even(count: PositiveOrZeroInteger): boolean { return count < 1 ? true : odd(count - 1); }
function odd(count: PositiveOrZeroInteger): boolean { return count < 1 ? false : even(count - 1); }
