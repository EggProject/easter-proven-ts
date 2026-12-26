import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
interface Item { price: PositiveOrZeroNumber }
interface Weak { price: number }
const saved: Weak[] = [];
export function spoil(): void { for (const kept of saved) { kept.price = -1; } }
function keepEntries(items: Item[]): void { for (const [, one] of items.entries()) { saved.push(one); } }
function made(): Item {
  const item: Item = { price: 5 };
  keepEntries([item]);
  return item;
}
export function priceOf(item: Item): PositiveOrZeroNumber { return item.price; }
export function run(): PositiveOrZeroNumber { const item = made(); spoil(); return priceOf(item); }

