import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
function store(items: Map<string, Raw>, item: Raw): Raw { return items.getOrInsertComputed("tea", (): Raw => item); }
export function use(item: Raw): PositiveOrZeroNumber { if (!Number.isFinite(item.price) || item.price < 0) { return 0; } const items: Map<string, Raw> = new Map<string, Raw>(); store(items, item).price = -1; return item.price; }
