import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
const saved: Raw[] = [];
function keep(item: Promise<Raw>): void { void item.then((each: Raw): void => { saved.push(each); }); }
export async function use(item: Raw): Promise<void> { keep(Promise.resolve(item)); item.price = 0; }
