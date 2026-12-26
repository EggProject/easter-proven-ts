import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
import * as a from "./correct-function-b";
export function use(item: Raw): PositiveOrZeroNumber { if (!Number.isFinite(item.price) || item.price < 0) { return 0; } a.glance(item); return item.price; }
