import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
interface Item { price: PositiveOrZeroNumber; name: string }
interface Weak { price: number }
export function priceOf(item: { price: PositiveOrZeroNumber }): PositiveOrZeroNumber { return item.price; }
const cache = new Map<string, Item>();
export function fill(): void { const items: Item[] = [{ price: 1, name: "a" }]; for (const one of items) { const name = one.name; cache.set(name, one); } }
