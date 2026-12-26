import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
const saved: (() => number)[] = [];
export function use(total: Raw): void { ((): void => { saved.push((): number => total.price); })(); total.price = 1; }
