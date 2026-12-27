import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
interface Item { price: PositiveOrZeroNumber; name: string }
interface Fixed { readonly price: PositiveOrZeroNumber; readonly name: string }
const kept: Fixed[] = [];
function keep(item: Fixed): void { kept.push(item); }
interface Order { item: Fixed; note: string }
export function report(order: Order): string { keep(order.item); return order.note; }
