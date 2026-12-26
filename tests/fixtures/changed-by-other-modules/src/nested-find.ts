import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Raw { price: number }
export interface Outer { inner: Raw; list: Raw[] }
export function control(): PositiveOrZeroNumber { return -1; }
export function use(): PositiveOrZeroNumber { const box: Raw[] = [{ price: 1 }]; const reset = (): void => { const first = box.find((each: Raw): boolean => each.price > 0); if (first !== undefined) { first.price = -1; } }; reset(); const first = box[0]; if (first === undefined) { return 1; } return first.price; }
