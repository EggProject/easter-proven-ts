import type { PositiveNumber, PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
export interface Box { load?: () => Promise<PositiveNumber>; }
export async function use(box: Box): Promise<PositiveNumber> { const item = await box.load?.(); return item === undefined ? 1 : item; }
export async function either(box: Box): Promise<PositiveNumber | undefined> { return await box.load?.(); }
