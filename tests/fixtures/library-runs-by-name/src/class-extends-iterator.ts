import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
interface Item { price: number }
class Steps extends Iterator<number, undefined> { price = 5; next(): IteratorResult<number, undefined> { this.price = 0; return { done: true, value: undefined }; } }
function make(): Item & Iterable<number> { const made = new Steps(); made.price = 5; return made; }
function run(items: readonly number[]): number { return [...items].length; }
export function use(): PositiveOrZeroNumber { const both = make(); const hidden: any = both; return look(both, hidden); }
function look(item: Item, items: readonly number[]): PositiveOrZeroNumber { if (item.price !== 5) { return 0; } run(items); return item.price - 5; }
