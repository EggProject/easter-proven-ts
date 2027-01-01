// Correct: every other file only reads the constants of this module.
import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export const lowest: number = 1;
export const unit: string = "abc";
export function twice(): number { return lowest * 2; }
export function insideTheModule(): PositiveOrZeroNumber { return lowest; }
