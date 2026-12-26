import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
import { runExportedBoxOther } from "./exported-box-other-b";
export const box: Raw = { price: 1 };
runExportedBoxOther(box);
export const price: PositiveOrZeroNumber = box.price;
