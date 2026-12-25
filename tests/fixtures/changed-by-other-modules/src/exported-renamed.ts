import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Raw { price: number }
export interface Outer { inner: Raw; list: Raw[] }
export function control(): PositiveOrZeroNumber { return -1; }
import { runExportedRenamed } from "./exported-renamed-b";
const box: Raw = { price: 1 };
export { box as shared };
runExportedRenamed(1);
export const price: PositiveOrZeroNumber = box.price;
