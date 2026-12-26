import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
import { runExportedBox } from "./exported-box-b";
export const box: Raw = { price: 1 };
runExportedBox({ price: 1 });
export const price: PositiveOrZeroNumber = box.price;
