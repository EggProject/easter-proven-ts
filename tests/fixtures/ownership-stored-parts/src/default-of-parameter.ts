import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
interface Item { price: PositiveOrZeroNumber; name: string }
interface Weak { price: number }
export function priceOf(item: { price: PositiveOrZeroNumber }): PositiveOrZeroNumber { return item.price; }
interface Options { item?: Weak }
const saved: Weak[] = [];
function keep(mine: Item, { item = mine }: Options): void { saved.push(item); }
export function run(): PositiveOrZeroNumber { const mine: Item = { price: 5, name: "a" }; keep(mine, {}); for (const kept of saved) { kept.price = -1; } return priceOf(mine); }
