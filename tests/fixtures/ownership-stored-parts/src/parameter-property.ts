import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
interface Item { price: PositiveOrZeroNumber }
interface Weak { price: number }
const saved: Weak[] = [];
export function spoil(): void { for (const kept of saved) { kept.price = -1; } }
class Holder { constructor(public item: Weak) {} }
const holders: Holder[] = [];
function spoilHolders(): void { for (const holder of holders) { holder.item.price = -1; } }
function made(): Item {
  const item: Item = { price: 5 };
  holders.push(new Holder(item));
  return item;
}
export function priceOf(item: Item): PositiveOrZeroNumber { return item.price; }
export function run(): PositiveOrZeroNumber { const item = made(); spoilHolders(); return priceOf(item); }
