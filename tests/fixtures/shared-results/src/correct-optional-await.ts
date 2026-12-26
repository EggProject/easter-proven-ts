import type { PositiveNumber, PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
export async function checked(raw: Raw): Promise<Item> { if (!Number.isFinite(raw.price) || raw.price < 0) { return { price: 0 }; } return raw; }
export interface Box { checked?: (raw: Raw) => Promise<PositiveNumber>; }
export async function use(box: Box, raw: Raw): Promise<PositiveNumber | undefined> { const item = await box.checked?.(raw); return item; }
