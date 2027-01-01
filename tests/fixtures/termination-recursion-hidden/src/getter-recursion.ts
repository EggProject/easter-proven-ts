import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

class Item { get price(): number { return this.price; } }
export function f(): PositiveOrZeroNumber { const item = new Item(); const price = item.price; return 1; }
