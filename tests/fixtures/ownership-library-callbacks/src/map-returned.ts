import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
const saved: (() => number)[] = [];
export function use(items: number[], total: Raw): (() => number)[] { const all: (() => number)[] = items.map((): (() => number) => (): number => total.price); total.price = 1; return all; }
