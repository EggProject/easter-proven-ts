import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Raw { price: number }
export interface Outer { inner: Raw; list: Raw[] }
export function control(): PositiveOrZeroNumber { return -1; }
import { runExportedPattern } from "./exported-pattern-b";
const outer: Outer = { inner: { price: 1 }, list: [] };
export const { inner } = outer;
runExportedPattern(1);
export const price: PositiveOrZeroNumber = outer.inner.price;
