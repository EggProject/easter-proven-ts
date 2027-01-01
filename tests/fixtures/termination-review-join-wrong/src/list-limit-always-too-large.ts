import type { PositiveOrZeroInteger } from "@easter-proven-ts/types";
export function filledByConstant(): number { const limit: number = 5000000000; const values: number[] = []; while (values.length < limit) { values.push(1); } return 1; }
export function filledBehindATest(limit: PositiveOrZeroInteger): number { if (limit < 4294967296) { return 0; } const values: number[] = []; while (values.length < limit) { values.push(1); } return 1; }
export function filledToAnyNumber(limit: number): number { const values: number[] = []; while (values.length < limit) { values.push(1); } return 1; }
