import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
interface Item { price: PositiveOrZeroNumber; name: string }
interface Weak { price: number }
const saved: Weak[] = [];
const kept: Item[] = [];
export function spoil(): void { for (const one of saved) { one.price = -1; } }
export function read(item: Item): PositiveOrZeroNumber { return item.price; }
export function run(): void { const item: Item = { price: 5, name: "a" }; const items: Item[] = [item, item]; for (const one of items) { kept.push(one); one.price = 3; } }
