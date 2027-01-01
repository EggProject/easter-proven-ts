import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

function g(value: PositiveOrZeroNumber): PositiveOrZeroNumber { return f(value); }
export function f(value: PositiveOrZeroNumber): PositiveOrZeroNumber { return g(value); }
