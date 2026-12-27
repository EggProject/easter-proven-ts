import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
export function use(items: Map<string, Raw>): void { items.getOrInsert("tea", { price: 1 }); items.getOrInsertComputed("milk", (): Raw => ({ price: 1 })); items.clear(); }
