import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Raw { price: number }
export interface Outer { inner: Raw; list: Raw[] }
export function control(): PositiveOrZeroNumber { return -1; }
import { runExportedArray } from "./exported-array-b";
export const all: number[] = [1, 2];
runExportedArray(1);
export const count: 2 = all.length as 2;
export const first: PositiveOrZeroNumber = all[0] ?? 1;
