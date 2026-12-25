import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
const saved: (() => number)[] = [];
function run(work: () => void): void { work(); }
export function use(total: Raw): void { total.price = 1; run((): void => { saved.push((): number => total.price); }); }
