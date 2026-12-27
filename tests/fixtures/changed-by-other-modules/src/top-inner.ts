import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Raw { price: number }
export interface Outer { inner: Raw; list: Raw[] }
export function control(): PositiveOrZeroNumber { return -1; }
const box: Outer = { inner: { price: 1 }, list: [] };
export function reset(): void { box.inner.price = -1; }
reset();
export const price: PositiveOrZeroNumber = box.inner.price;
