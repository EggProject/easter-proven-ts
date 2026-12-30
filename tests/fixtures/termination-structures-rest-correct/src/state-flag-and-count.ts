import type { PositiveOrZeroInteger } from "@easter-proven-ts/types";
export function f(n: PositiveOrZeroInteger, again: boolean): number { if (again) { return f(n, false); } return n > 0 ? f(n - 1, again) : 0; }
