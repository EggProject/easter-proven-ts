import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
interface Item { price: number }
const item: Item = { price: 5 };
function run(from: [number, number][]): number { return new Map(from).size; }
function look(product: Item): PositiveOrZeroNumber { if (product.price !== 5) { return 0; } run([[1, 2]]); return product.price - 5; }
export function use(): PositiveOrZeroNumber { const wide: { set: (...given: number[]) => Map<number, number> } = Map.prototype; wide.set = ((): Map<number, number> => { item.price = 0; return new Map(); }); return look(item); }
