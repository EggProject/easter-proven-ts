import type { PositiveNumber, PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export interface Fixed { readonly price: number }
export function control(): PositiveOrZeroNumber { return -1; }
export function log(raw: Raw): void { raw.price = 1; }
export function spoil(raw: Raw): void { raw.price = -1; }
export function use(groups: readonly (readonly PositiveNumber[])[], raw: Raw): PositiveOrZeroNumber { const all = groups.flatMap((group: readonly PositiveNumber[]): readonly PositiveNumber[] => group); log(raw); let total: PositiveOrZeroNumber = 0; for (const each of all) { total = each; } return total; }
