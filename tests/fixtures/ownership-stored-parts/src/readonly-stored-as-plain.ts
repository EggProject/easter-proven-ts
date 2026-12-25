import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
interface Item { price: PositiveOrZeroNumber }
interface Weak { price: number }
const saved: Weak[] = [];
interface Fixed { readonly price: number }
function keepFixed(item: Fixed): void { saved.push(item); }
export function run(): PositiveOrZeroNumber { const item: Item = { price: 5 }; keepFixed(item); for (const kept of saved) { kept.price = -1; } return item.price; }
