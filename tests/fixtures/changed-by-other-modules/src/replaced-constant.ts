// As CommonJS, a module is an object whose members are its exports, and replaced-constant-b.ts gives three of them another value.
import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export const lowest: number = 1;
export const most: number = 9;
export const unit: string = "abc";
export const untouched: number = 1;
export function insideTheModule(): PositiveOrZeroNumber { return lowest; }
