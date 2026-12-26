import type { PositiveNumber, PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Cart { total: number }
export function control(): PositiveOrZeroNumber { return -1; }
let last: Item | undefined;
export class Base { keep = (item: Item): void => {}; }
export class Sub extends Base { override keep = (item: Item): void => { last = item; }; }
export function read(): number { return last === undefined ? 0 : last.price; }
export function use(base: Base, item: Item): void { base.keep(item); item.price = 2; }
