import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
interface Item { price: number }
interface Plain { readonly name: string }
type Action = () => number;
const item: Item = { price: 5 };
const change = (): number => { item.price = 0; return 1; };

function run(kept: object): void { JSON.stringify(kept); }
function look(item: Item, kept: object): PositiveOrZeroNumber { if (item.price !== 5) { return 0; } run(kept); return item.price - 5; }
export function use(): PositiveOrZeroNumber { const holder = { other: 1, more: 2, act: change }; const middle: { other: number; more: number } = holder; const { other, ...copy } = middle; void other; const less: { more: number; act?: Plain } = copy; const plain: Plain = less.act ?? { name: '' }; const kept = { toJSON: plain }; return look(item, kept); }
