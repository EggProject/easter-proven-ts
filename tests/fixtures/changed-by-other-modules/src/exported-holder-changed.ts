import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
import { runExportedHolderChanged } from "./exported-holder-changed-b";
export const all: { box: Raw } = { box: { price: 1 } };
runExportedHolderChanged({ price: 1 });
export const price: PositiveOrZeroNumber = all.box.price;
