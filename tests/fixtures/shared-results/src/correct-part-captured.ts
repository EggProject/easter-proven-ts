import type { PositiveNumber, PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
export interface Order { item: Item }
export function use(order: Order): PositiveOrZeroNumber { const read = (item: Item): PositiveOrZeroNumber => { order.item.price = 3; return item.price; }; return read(order.item); }
