import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
interface Item { a: number }
export function given(list: readonly Item[] | string): PositiveOrZeroNumber { return list.length; }
export function made(): PositiveOrZeroNumber { const list: readonly Item[] | string = [{ a: 1 }]; return list.length; }
export function mapped(items: readonly Item[]): PositiveOrZeroNumber { const list: readonly number[] | string = items.map((item: Item): number => item.a); return list.length; }
export function chosen(items: readonly Item[], text: string): PositiveOrZeroNumber { const list = text === "a" ? items : text; return list.length; }
