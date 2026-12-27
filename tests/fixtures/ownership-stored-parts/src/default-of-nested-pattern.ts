import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
interface Item { price: PositiveOrZeroNumber }
interface Weak { price: number }
export function priceOf(item: Item): PositiveOrZeroNumber { return item.price; }
function made(): Item { const item: Item = { price: 5 }; const none: Weak[] = []; const [first = item]: Weak[] = none; saved.push(first); return item; }
const saved: Weak[] = [];
export function spoil(): void { for (const kept of saved) { kept.price = -1; } }
export function run(): PositiveOrZeroNumber { const item = made(); spoil(); return priceOf(item); }

