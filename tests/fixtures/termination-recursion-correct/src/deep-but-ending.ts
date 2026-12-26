import type { PositiveOrZeroInteger } from "@easter-proven-ts/types";
export function f(count: PositiveOrZeroInteger): PositiveOrZeroInteger { return count < 1 ? 0 : f(count - 1); }
