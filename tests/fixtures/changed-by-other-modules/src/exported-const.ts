import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
import { runExportedConst } from "./exported-const-b";
const box: Raw = { price: 1 };
export const holder = { reset(): void { box.price = -1; } };
runExportedConst(box);
export const price: PositiveOrZeroNumber = box.price;
