import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
function store(items: Map<string, Item>, item: Item): void { items.getOrInsertComputed("tea", (): Item => item); }
export function use(items: Map<string, Item>, item: Item): void { store(items, item); item.price = 0; }
