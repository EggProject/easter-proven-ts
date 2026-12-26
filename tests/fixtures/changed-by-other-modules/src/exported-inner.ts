import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Raw { price: number }
export interface Outer { inner: Raw; list: Raw[] }
export function control(): PositiveOrZeroNumber { return -1; }
import { runExportedInner } from "./exported-inner-b";
export const box: Outer = { inner: { price: 1 }, list: [] };
runExportedInner(1);
export const price: PositiveOrZeroNumber = box.inner.price;
