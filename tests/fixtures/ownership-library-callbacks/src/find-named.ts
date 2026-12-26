import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
const saved: (() => number)[] = [];
export function use(items: number[], total: Raw): void { items.forEach((): void => { const read = (): number => total.price; saved.push(read); }); total.price = 0; }
