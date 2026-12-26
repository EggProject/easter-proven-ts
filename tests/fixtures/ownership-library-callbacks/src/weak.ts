import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
function store(items: WeakMap<Raw, Raw>, key: Raw, item: Raw): void { items.getOrInsert(key, item); }
export function use(items: WeakMap<Raw, Raw>, key: Raw, item: Raw): void { store(items, key, item); item.price = 0; }
