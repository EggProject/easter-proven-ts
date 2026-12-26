import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
interface Item { price: number }
interface Plain { readonly name: string }
interface Held { x: number; act: Plain }
interface Maybe { x: number; act?: Plain }
type Action = () => number;
const item: Item = { price: 5 };
const none: Plain = { name: '' };
const change = (): number => { item.price = 0; return 1; };
function isHeld(value: object): value is Held { return value !== null; }
function run(kept: object): void { JSON.stringify(kept); }
function look(item: Item, kept: object): PositiveOrZeroNumber { if (item.price !== 5) { return 0; } run(kept); return item.price - 5; }
export function use(): PositiveOrZeroNumber { const all: object[] = [{ act: change }]; const plain = all.filter(isHeld)[0]?.act ?? none; const kept = { toJSON: plain }; return look(item, kept); }
