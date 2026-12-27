import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
function shout(text: string): string { return text.replace(/a/u, (part: string): string => part.toUpperCase()); }
export function use(text: string): string { return shout(text); }
