import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Raw { price: number }
export interface Outer { inner: Raw; list: Raw[] }
export function control(): PositiveOrZeroNumber { return -1; }
import { runExportedHolder } from "./exported-holder-b";
const box: Raw = { price: 1 };
export const holder: { inner: Raw } = { inner: box };
runExportedHolder(1);
export const price: PositiveOrZeroNumber = box.price;
