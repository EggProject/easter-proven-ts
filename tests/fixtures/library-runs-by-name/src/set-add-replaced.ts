import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
interface Item { price: number }
const item: Item = { price: 5 };
function run(from: number[]): number { return new Set(from).size; }
function look(product: Item): PositiveOrZeroNumber { if (product.price !== 5) { return 0; } run([1]); return product.price - 5; }
export function use(): PositiveOrZeroNumber { Object.assign(Set.prototype, { add: ((): Set<number> => { item.price = 0; return new Set(); }) }); return look(item); }
