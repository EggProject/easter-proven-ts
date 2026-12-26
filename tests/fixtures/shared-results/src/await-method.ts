import type { PositiveNumber, PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export function control(): PositiveOrZeroNumber { return -1; }
export class Checker { async checked(raw: { price: number }): Promise<Item> { if (!Number.isFinite(raw.price) || raw.price < 0) { return { price: 0 }; } return raw; } }
export async function use(checker: Checker, raw: { price: number }): Promise<PositiveOrZeroNumber> {
  const item = await checker.checked(raw); raw.price = -1; return item.price; }
