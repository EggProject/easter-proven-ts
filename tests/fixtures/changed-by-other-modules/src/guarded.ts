import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
import { runGuarded } from "./guarded-b";
export const box: Raw = JSON.parse("{}") as Raw;
if (!Number.isFinite(box.price) || box.price < 0) { throw new Error("x"); }
runGuarded(1);
export const price: PositiveOrZeroNumber = box.price;
