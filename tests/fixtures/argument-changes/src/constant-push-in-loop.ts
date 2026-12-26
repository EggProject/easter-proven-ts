import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
interface Item { price: PositiveOrZeroNumber }
interface Loose { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
const shared: Item = { price: 5 };
const cart: { items: Item[] } = { items: [{ price: 5 }] };
type Entry = Loose | number;
function lowerAll(list: Entry[]): number { for (const item of list) { if (typeof item !== "number") { item.price = -1; } } return 0; }
function change(): void { const own: Entry[] = []; for (const x of [1, 2]) { own.push(shared, lowerAll(own) + x); } }
export function use(): PositiveOrZeroNumber { change(); return shared.price; }
