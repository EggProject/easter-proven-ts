import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
interface Item { price: PositiveOrZeroNumber }
interface Weak { price: number }
export function priceOf(item: Item): PositiveOrZeroNumber { return item.price; }
interface Options { item?: Weak }
function made(options: Options): Item { const mine: Item = { price: 5 }; const { item = mine } = options; saved.push(item); return mine; }
const saved: Weak[] = [];
export function spoil(): void { for (const kept of saved) { kept.price = -1; } }
export function run(): PositiveOrZeroNumber { const item = made({}); spoil(); return priceOf(item); }
