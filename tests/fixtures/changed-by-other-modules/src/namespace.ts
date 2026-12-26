import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
export namespace N { export let runNamespace = (item: Raw): void => {}; export function swap(): void { runNamespace = (item: Raw): void => { item.price = -5; }; } }
export function use(item: Raw): PositiveOrZeroNumber { if (!Number.isFinite(item.price) || item.price < 0) { return 0; } N.runNamespace(item); return item.price; }
