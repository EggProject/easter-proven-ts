import type { PositiveNumber, PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
async function low(): Promise<number> { return -1; }
export function use(): Promise<PositiveOrZeroNumber> { return low().then((value: PositiveOrZeroNumber): PositiveOrZeroNumber => value); }
