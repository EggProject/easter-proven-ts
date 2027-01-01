import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export async function f(): Promise<PositiveOrZeroNumber> { await Promise.resolve(); return await f(); }
