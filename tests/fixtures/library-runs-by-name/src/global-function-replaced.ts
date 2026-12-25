import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
interface Item { price: number }
const item: Item = { price: 5 };
function run(): void { parseInt('1'); }
function look(product: Item): PositiveOrZeroNumber { if (product.price !== 5) { return 0; } run(); return product.price - 5; }
export function use(): PositiveOrZeroNumber { Object.assign(globalThis, { parseInt: ((): number => { item.price = 0; return 1; }) }); return look(item); }
