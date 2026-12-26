import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Raw { price: number }
export interface Outer { inner: Raw; list: Raw[] }
export function control(): PositiveOrZeroNumber { return -1; }
import { runExportedDefaultNamed } from "./exported-default-named-b";
const box: Raw = { price: 1 };
export default box;
runExportedDefaultNamed(1);
export const price: PositiveOrZeroNumber = box.price;
