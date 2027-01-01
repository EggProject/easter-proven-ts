import "./correct-constant-b";
import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
import { lowest, unit } from "./correct-constant";
export function namedLowest(): PositiveOrZeroNumber { return lowest; }
export function lengthOfUnit(): PositiveOrZeroNumber { return unit.length - 3; }
export function count(): number { let sum = 0; for (let at = 0; at < lowest; at += 1) { sum += 1; } return sum; }
