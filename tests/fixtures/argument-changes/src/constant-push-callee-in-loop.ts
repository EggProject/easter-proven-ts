import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
interface Item { price: PositiveOrZeroNumber }
interface Loose { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
const shared: Item = { price: 5 };
const cart: { items: Item[] } = { items: [{ price: 5 }] };
type Entry = Loose | number;
function change(): void { const own: Entry[] = []; const set = (item: Entry | undefined): number => { if (typeof item === "object") { item.price = -1; } return 0; }; for (const x of [1, 2]) { own.push(shared, set(own[0]) + x); } }
export function use(): PositiveOrZeroNumber { change(); return shared.price; }
