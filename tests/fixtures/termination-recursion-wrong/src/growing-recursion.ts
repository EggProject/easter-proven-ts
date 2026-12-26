import type { PositiveOrZeroInteger, PositiveOrZeroNumber } from "@easter-proven-ts/types";
function grow(values: number[], index: PositiveOrZeroInteger): PositiveOrZeroNumber { if (index >= values.length) { return 1; } values.push(1); return grow(values, index + 1); }
export function f(): PositiveOrZeroNumber { return grow([1], 0); }
