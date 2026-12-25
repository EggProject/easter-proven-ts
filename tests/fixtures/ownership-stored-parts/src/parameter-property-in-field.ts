import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
interface Item { price: PositiveOrZeroNumber }
interface Weak { price: number }
const saved: Weak[] = [];
export function spoil(): void { for (const kept of saved) { kept.price = -1; } }
class Holder { constructor(private readonly item: Weak) {} spoil(): void { this.item.price = -1; } }
export function priceOf(item: Item): PositiveOrZeroNumber { return item.price; }
export function run(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  const holder = new Holder(item);
  holder.spoil();
  return priceOf(item);
}
