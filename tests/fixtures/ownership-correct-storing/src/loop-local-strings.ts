import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
interface Item { price: PositiveOrZeroNumber; name: string }
interface Fixed { readonly price: PositiveOrZeroNumber; readonly name: string }
const rows: string[][] = [];
export function fill(table: string[][]): void { for (const row of table) { rows.push(row); } }
