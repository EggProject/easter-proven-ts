import type { PositiveNumber, PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
export interface Shop { limit(): PositiveNumber; }
export interface City { shop?: Shop }
export function use(city: City): PositiveNumber | undefined { return city.shop?.limit(); }
export function other(city: City): PositiveNumber { const limit = city.shop?.limit(); return limit === undefined ? -1 : limit; }
