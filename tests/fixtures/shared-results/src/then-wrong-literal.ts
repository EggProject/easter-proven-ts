import type { PositiveNumber, PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
export function use(): Promise<PositiveOrZeroNumber> { return Promise.resolve({ price: -1 }).then((item: Item): PositiveOrZeroNumber => item.price); }
