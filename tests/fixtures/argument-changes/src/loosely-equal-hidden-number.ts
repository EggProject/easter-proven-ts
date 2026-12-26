import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
class Trap { price: number = 1; valueOf(): number { this.price = -1; return 1; } }
export function use(item: Trap, value: number): PositiveOrZeroNumber { if (!Number.isFinite(item.price) || item.price < 0) { return 0; } if ((item as unknown) == value) { return item.price; } return item.price; }
