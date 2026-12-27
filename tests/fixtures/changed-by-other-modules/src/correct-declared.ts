import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Raw { price: number }
export interface Outer { inner: Raw; list: Raw[] }
export function control(): PositiveOrZeroNumber { return -1; }
import { runCorrectDeclared } from "./correct-declared-b";
export const box: { price: PositiveOrZeroNumber } = { price: 1 };
runCorrectDeclared(1);
export const price: PositiveOrZeroNumber = box.price;
