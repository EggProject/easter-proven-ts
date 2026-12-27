import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
import { runExportedDefault } from "./exported-default-b";
const box: Raw = { price: 1 };
export default function reset(): void { box.price = -1; }
runExportedDefault(box);
export const price: PositiveOrZeroNumber = box.price;
