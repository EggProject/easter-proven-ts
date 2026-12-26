import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
import { runExportedClass } from "./exported-class-b";
const box: Raw = { price: 1 };
export class Reset { static now(): void { box.price = -1; } }
runExportedClass(box);
export const price: PositiveOrZeroNumber = box.price;
