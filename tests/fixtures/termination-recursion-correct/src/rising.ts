import type { PositiveOrZeroInteger } from "@easter-proven-ts/types";
export function count(index: PositiveOrZeroInteger, limit: PositiveOrZeroInteger): PositiveOrZeroInteger { return index >= limit ? 0 : count(index + 1, limit); }
