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
function add(held: { x: number }): void { const wide: { x: number; act?: Action } = held; wide.act = change; }
function read(held: { y: number }): Plain { const maybe: { y: number; act?: Plain } = held; return maybe.act ?? none; }
function run(kept: object): void { JSON.stringify(kept); }
function look(item: Item, kept: object): PositiveOrZeroNumber { if (item.price !== 5) { return 0; } run(kept); return item.price - 5; }
export function use(): PositiveOrZeroNumber { const some = { x: 1, y: 2 }; add(some); const plain = read(some); const kept = { toJSON: plain }; return look(item, kept); }
