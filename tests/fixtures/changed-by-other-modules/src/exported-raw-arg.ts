import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Raw { price: number }
export interface Outer { inner: Raw; list: Raw[] }
export function control(): PositiveOrZeroNumber { return -1; }
import { runExportedRawArg } from "./exported-raw-arg-b";
const box: Raw = { price: 1 };
export function reset(): void { box.price = -1; }
runExportedRawArg(1);
export const price: PositiveOrZeroNumber = box.price;
