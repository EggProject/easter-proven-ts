import type { PositiveNumber, PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
export function use(pending: Promise<number>): Promise<PositiveOrZeroNumber> { return pending.then((value: PositiveOrZeroNumber): PositiveOrZeroNumber => value); }
