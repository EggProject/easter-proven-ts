import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Raw { price: number }
export interface Outer { inner: Raw; list: Raw[] }
export function control(): PositiveOrZeroNumber { return -1; }
export function use(): PositiveOrZeroNumber { const box: Outer = { inner: { price: 1 }, list: [] }; const reset = (): void => { const inner = box.inner; inner.price = -1; }; reset(); return box.inner.price; }
