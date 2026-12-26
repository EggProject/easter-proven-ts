import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
const saved: (() => number)[] = [];
function run(work: () => void): void { work(); }
export function use(items: number[], total: { readonly price: number }): number { items.forEach((): void => { saved.push((): number => total.price); }); return total.price; }
