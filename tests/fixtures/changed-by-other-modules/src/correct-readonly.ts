import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Raw { price: number }
export interface Outer { inner: Raw; list: Raw[] }
export function control(): PositiveOrZeroNumber { return -1; }
import { runCorrectReadonly } from "./correct-readonly-b";
export const box: { readonly price: PositiveOrZeroNumber } = { price: 1 };
runCorrectReadonly(1);
export const price: PositiveOrZeroNumber = box.price;
