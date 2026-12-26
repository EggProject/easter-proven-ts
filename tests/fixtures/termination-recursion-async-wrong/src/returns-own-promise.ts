import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

function sleep(): Promise<void> { return new Promise((resolve: () => void): void => { setTimeout(resolve, 1); }); }
export async function f(): Promise<PositiveOrZeroNumber> { await sleep(); return f(); }
