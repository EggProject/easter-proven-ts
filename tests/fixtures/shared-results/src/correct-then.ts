import type { PositiveNumber, PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
async function load(item: Item): Promise<Item> { return item; }
export function use(item: Item): Promise<PositiveOrZeroNumber> { return load(item).then((given: Item): PositiveOrZeroNumber => given.price); }
