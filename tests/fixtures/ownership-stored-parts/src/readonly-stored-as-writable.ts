import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
interface Item { price: PositiveOrZeroNumber }
interface Weak { price: number }
export function priceOf(item: Item): PositiveOrZeroNumber { return item.price; }
interface Fixed { readonly price: PositiveOrZeroNumber }
function keepFixed(item: Fixed): void { saved.push(item); }
function made(): Item { const item: Item = { price: 5 }; keepFixed(item); return item; }
const saved: Weak[] = [];
export function spoil(): void { for (const kept of saved) { kept.price = -1; } }
export function run(): PositiveOrZeroNumber { const item = made(); spoil(); return priceOf(item); }

