import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
import { runExportedLater } from "./exported-later-b";
const box: Raw = { price: 1 };
function reset(): void { box.price = -1; }
export { reset };
runExportedLater(box);
export const price: PositiveOrZeroNumber = box.price;
