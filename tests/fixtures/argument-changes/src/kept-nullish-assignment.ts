import type { PositiveNumber, PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Cart { total: number }
export function control(): PositiveOrZeroNumber { return -1; }
let kept: Item | undefined;
function keep(item: Item): void { kept ??= item; }
export function read(): number { return kept === undefined ? 0 : kept.price; }
export function use(): void { const item: Item = { price: 1 }; keep(item); item.price = 2; }
