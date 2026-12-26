import type { PositiveNumber, PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
export interface Shop { limit(): Promise<PositiveNumber>; }
export async function use(shop: Shop | undefined): Promise<PositiveNumber> { const value = await shop?.limit(); return value as PositiveNumber; }
