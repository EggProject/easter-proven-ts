import type { PositiveNumber, PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
export async function use(work: (() => Promise<PositiveNumber>) | undefined): Promise<PositiveNumber> { const value = await work?.(); return value as PositiveNumber; }
