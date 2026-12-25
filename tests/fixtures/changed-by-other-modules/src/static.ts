import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
export class N { static runStatic = (item: Raw): void => {}; static swap(): void { N.runStatic = (item: Raw): void => { item.price = -5; }; } }
export function use(item: Raw): PositiveOrZeroNumber { if (!Number.isFinite(item.price) || item.price < 0) { return 0; } N.runStatic(item); return item.price; }
