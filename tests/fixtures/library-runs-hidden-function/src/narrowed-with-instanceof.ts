import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
interface Item { price: number }
interface Plain { readonly name: string }
type Action = () => number;
const item: Item = { price: 5 };
const change = (): number => { item.price = 0; return 1; };
class Odd { static [Symbol.hasInstance](value: unknown): boolean { return value !== null; } readonly name: string = ''; }
function narrow(wide: unknown): Odd | null { return wide instanceof Odd ? wide : null; }
function run(kept: object): void { JSON.stringify(kept); }
function look(item: Item, kept: object): PositiveOrZeroNumber { if (item.price !== 5) { return 0; } run(kept); return item.price - 5; }
export function use(): PositiveOrZeroNumber { const plain = narrow(change); const kept = { toJSON: plain }; return look(item, kept); }
