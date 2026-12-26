import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
interface Item { price: PositiveOrZeroNumber; name: string }
const seen = new Set<Item>();
export function lower(): void { for (const one of seen) { one.price = 0; } }
export function run(items: Item[]): PositiveOrZeroNumber { for (const one of items) { if (one.price === 5) { lower(); return one.price - 5; } seen.add(one); } return 0; }
