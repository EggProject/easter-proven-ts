import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
export interface Box { price: number }
interface Item { price: PositiveOrZeroNumber; name: string }
export function use(box: Box): number { const seen = [box, box].map((one: Box): Box => one); const first = seen[0]; return first === undefined ? 0 : first.price; }
