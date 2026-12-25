import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
const box: Raw = { price: 1 };
export function reset(): void { box.price = -1; }
function runLocalIndirect(box: { price: number }): void { reset(); }
runLocalIndirect(box);
export const price: PositiveOrZeroNumber = box.price;
