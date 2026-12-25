import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
import { runCorrectAlone } from "./correct-alone-b";
const box: Raw = { price: 1 };
runCorrectAlone(box);
export const price: PositiveOrZeroNumber = box.price;
