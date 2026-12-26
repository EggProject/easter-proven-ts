import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
interface Item { price: PositiveOrZeroNumber; name: string }
const saved: Item[] = [];
export function keepAll(items: Item[]): void { for (const one of items) { saved.push(one); } }
