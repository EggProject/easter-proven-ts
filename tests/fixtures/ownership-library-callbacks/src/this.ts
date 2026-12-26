import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
const saved: (() => number)[] = [];
function run(work: () => void): void { work(); }
export class Box { public price: number = 1; public use(items: number[]): void { items.forEach((): void => { saved.push((): number => this.price); }); this.price = 0; } }
