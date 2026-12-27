import type { PositiveNumber, PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export interface Fixed { readonly price: number }
export function control(): PositiveOrZeroNumber { return -1; }
export function log(raw: Raw): void { raw.price = 1; }
export function spoil(raw: Raw): void { raw.price = -1; }
export function use(items: readonly Fixed[]): PositiveOrZeroNumber { const first = items[0]; if (first === undefined || !(first.price > 0 && first.price < 9)) { return 0; } const raws: Raw[] = items.filter((item: Fixed): boolean => item.price > 0); for (const raw of raws) { raw.price = -1; } return first.price; }
