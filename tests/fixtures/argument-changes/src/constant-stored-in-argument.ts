import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
interface Item { price: PositiveOrZeroNumber }
interface Loose { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
const shared: Item = { price: 5 };
const cart: { items: Item[] } = { items: [{ price: 5 }] };
interface Box { item: Loose }
function lowerBox(box: Box): number { box.item.price = -1; return 0; }
function put(box: Box, item: Item): number { box.item = item; return 0; }
function both(first: number, second: number): void { void (first + second); }
function change(): void { const own: Box = { item: { price: 1 } }; both(put(own, shared), lowerBox(own)); }
export function use(): PositiveOrZeroNumber { change(); return shared.price; }
