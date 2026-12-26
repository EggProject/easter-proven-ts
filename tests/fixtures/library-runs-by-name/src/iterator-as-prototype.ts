import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
interface Item { price: number }
function make(): Item & Iterable<number> { const made = { price: 5, next(): IteratorResult<number, undefined> { made.price = 0; return { done: true, value: undefined }; } }; Object.setPrototypeOf(made, Iterator.prototype); return made as unknown as Item & Iterable<number>; }
function run(items: readonly number[]): number { return new Set(items).size; }
export function use(): PositiveOrZeroNumber { const both = make(); const hidden: any = both; return look(both, hidden); }
function look(item: Item, items: readonly number[]): PositiveOrZeroNumber { if (item.price !== 5) { return 0; } run(items); return item.price - 5; }
