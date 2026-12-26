import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
interface Item { price: PositiveOrZeroNumber }
interface Weak { price: number }
export function priceOf(item: Item): PositiveOrZeroNumber { return item.price; }
class Base { constructor(protected readonly item: Weak) {} }
class Holder extends Base { spoil(): void { this.item.price = -1; } }
export function run(): PositiveOrZeroNumber { const item: Item = { price: 5 }; const holder = new Holder(item); holder.spoil(); return priceOf(item); }
