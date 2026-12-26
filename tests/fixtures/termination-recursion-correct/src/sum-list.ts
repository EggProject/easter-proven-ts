import type { PositiveOrZeroInteger } from "@easter-proven-ts/types";
export function sum(values: readonly number[], index: PositiveOrZeroInteger): number { return index >= values.length ? 0 : sum(values, index + 1); }
