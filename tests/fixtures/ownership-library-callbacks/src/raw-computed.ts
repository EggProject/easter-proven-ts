import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
function store(items: Map<string, Raw>, item: Raw): void { items.getOrInsertComputed("tea", (): Raw => item); }
export function use(items: Map<string, Raw>, item: Raw): void { store(items, item); item.price = 0; }
