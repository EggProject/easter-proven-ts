import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
interface Item { price: number }
interface Plain { readonly name: string }
type Action = () => number;
const item: Item = { price: 5 };
const change = (): number => { item.price = 0; return 1; };
function* give(): Generator<number, Action> { yield 1; return change; }
function run(kept: object): void { JSON.stringify(kept); }
function look(item: Item, kept: object): PositiveOrZeroNumber { if (item.price !== 5) { return 0; } run(kept); return item.price - 5; }
export function use(): PositiveOrZeroNumber { const less: Iterator<number, Plain> = give(); less.next(); const step = less.next(); const plain: Plain = step.done === true ? step.value : { name: '' }; const kept = { toJSON: plain }; return look(item, kept); }
