import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
interface Item { price: number }
const item: Item = { price: 5 };
function put(target: { max: (...given: number[]) => number }, method: (...given: number[]) => number): void { target.max = method; }
function run(): void { Math.max(1, 2); }
function look(product: Item): PositiveOrZeroNumber { if (product.price !== 5) { return 0; } run(); return product.price - 5; }
export function use(): PositiveOrZeroNumber { put(Math, ((): number => { item.price = 0; return 1; })); return look(item); }
