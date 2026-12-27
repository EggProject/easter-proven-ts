import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
interface Item { price: PositiveOrZeroNumber; name: string }
export function run(): PositiveOrZeroNumber { const item: Item = { price: 5, name: "a" }; const items: Item[] = [item, item]; const done: Item[] = []; for (const one of items) { const first = done[0]; if (first !== undefined && first.price === 5) { one.price = 0; return first.price - 5; } done.push(one); } return 0; }
