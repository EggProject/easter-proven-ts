import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
interface Item { price: number }
function isBoth(value: unknown): value is Item & Iterable<number> { return typeof value === "object" && value !== null && "price" in value && typeof value.price === "number" && Symbol.iterator in value; }
function make(): Item & Iterable<number> { const made: unknown = Object.assign(Object.create(Iterator.prototype), { price: 5, next(): IteratorResult<number, undefined> {  return { done: true, value: undefined }; } }); if (!isBoth(made)) { throw new Error("no item"); } return made; }
function run(items: readonly number[]): void { for (const one of items) { void one; } }
export function use(): PositiveOrZeroNumber { const both = make(); const hidden: any = both; return look(both, hidden); }
function look(item: Item, items: readonly number[]): PositiveOrZeroNumber { if (item.price !== 5) { return 0; } run(items); return item.price - 5; }
