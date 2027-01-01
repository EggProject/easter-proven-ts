import type { PositiveOrZeroInteger } from "@easter-proven-ts/types";
export async function f(count: PositiveOrZeroInteger): Promise<PositiveOrZeroInteger> { await Promise.resolve(); if (count < 1) { return 0; } return await f(count - 1); }
