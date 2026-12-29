export class Order { public readonly items: number[] = [1, 2]; public get price(): number { this.items.push(9); return 1; } }
interface Priced { readonly items: readonly number[]; readonly price: number }
export function read(order: Order): number { const { items: [a, ...b], price } = order; return b.length * 10 + price + a * 0; }
export function byInterface(order: Priced): number { const { items: [a, ...b], price } = order; return b.length * 10 + price + a * 0; }
export function use(): number { return byInterface(new Order()); }
export function parameter({ items: [a, ...b] }: Order, { price }: Order): number { return b.length * 10 + price + a * 0; }
export class Lists { private readonly list: number[] = [1, 2]; public *[Symbol.iterator](): Generator<readonly number[], void, unknown> { yield this.list; this.list.push(9); yield this.list; } }
export function iterator(lists: Lists): number { const [[a, ...b], c] = lists; return b.length * 10 + a * 0 + (c === undefined ? 0 : 1); }
