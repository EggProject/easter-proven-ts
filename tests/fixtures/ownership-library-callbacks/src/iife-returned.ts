import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
const saved: (() => number)[] = [];
export function use(total: Raw): () => number { const read: () => number = ((): (() => number) => (): number => total.price)(); total.price = 1; return read; }
