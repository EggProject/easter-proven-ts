import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
const saved: (() => number)[] = [];
function run(work: () => void): void { work(); }
export function use(items: number[]): void { items.forEach((value: number): void => { const own: Raw = { price: value }; saved.push((): number => own.price); }); }
