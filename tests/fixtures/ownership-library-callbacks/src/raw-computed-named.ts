import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
const shared: Raw = { price: 1 };
function make(): Raw { return shared; }
export function use(items: Map<string, Raw>): PositiveOrZeroNumber { if (!Number.isFinite(shared.price) || shared.price < 0) { return 0; } items.getOrInsertComputed("tea", make).price = -1; return shared.price; }
