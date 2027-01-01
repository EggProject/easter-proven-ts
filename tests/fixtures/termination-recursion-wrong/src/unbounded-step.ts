import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function f(count: PositiveOrZeroNumber): PositiveOrZeroNumber { return count < 1 ? 0 : f(count - 1); }
