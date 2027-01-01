import type { PositiveInteger, PositiveOrZeroInteger } from "@easter-proven-ts/types";

export function fLeavesByAConditionCorrect(values: number[], limit: PositiveInteger): void { for (const value of values) { values.push(value); if (limit > 0) { break; } } }

export function fLeavesByBothBranchesCorrect(values: number[], limit: number): number { for (const value of values) { values.push(value); if (limit > 0) { break; } else { return 1; } } return 0; }

export function fWhileCorrect(limit: PositiveInteger): void { while (true) { if (limit > 0) { break; } } }
