import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
interface Item { price: PositiveOrZeroNumber; name: string }
export function run(items: Item[]): PositiveOrZeroNumber { let before: Item | undefined = undefined; const kept: Item[] = []; for (const one of items) { if (before !== undefined && before.price === 5) { one.price = 0; return before.price - 5; } before = one; kept.push(one); } return 0; }
