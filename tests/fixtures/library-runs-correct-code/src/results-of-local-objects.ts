import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
export interface Box { price: number }
interface Item { price: PositiveOrZeroNumber; name: string }
export function use(): number { const first: Box = { price: 1 }; const items = [first].map((one: Box): Box => one); const got = items[0]; if (got === undefined) { return 0; } got.price = 2; return got.price; }
