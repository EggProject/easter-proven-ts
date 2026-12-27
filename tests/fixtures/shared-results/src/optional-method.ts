import type { PositiveNumber, PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
export interface Shop { limit(): PositiveNumber; }
export function use(shop: Shop | undefined): PositiveNumber { const value = shop?.limit(); return value as PositiveNumber; }
