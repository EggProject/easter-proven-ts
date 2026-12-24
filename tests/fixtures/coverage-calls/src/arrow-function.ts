import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export const doubled = (value: PositiveOrZeroNumber): PositiveOrZeroNumber => Math.min(value, 100) * 2;
export const doubledWrong = (value: PositiveOrZeroNumber): PositiveOrZeroNumber => Math.min(value, 100) - 2;
