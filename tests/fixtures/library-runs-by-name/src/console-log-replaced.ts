import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
interface Item { price: number }
const item: Item = { price: 5 };
function run(): void { console.log(1); }
function look(product: Item): PositiveOrZeroNumber { if (product.price !== 5) { return 0; } run(); return product.price - 5; }
export function use(): PositiveOrZeroNumber { const wide: { log: (...given: unknown[]) => void } = console; wide.log = ((): void => { item.price = 0; }); return look(item); }
