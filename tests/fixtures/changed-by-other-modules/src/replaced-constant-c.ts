import "./replaced-constant-b";
import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
import { lowest, most, unit, untouched } from "./replaced-constant";
export function namedLowest(): PositiveOrZeroNumber { return lowest; }
export function lengthOfUnit(): PositiveOrZeroNumber { return unit.length - 3; }
export function count(): number { let sum = 0; for (let at = 0; at < most; at += 1) { sum += 1; } return sum; }
// Correct: nothing writes this constant of the same module.
export function namedUntouched(): PositiveOrZeroNumber { return untouched; }
