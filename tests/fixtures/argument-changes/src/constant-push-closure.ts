import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
interface Item { price: PositiveOrZeroNumber }
interface Loose { price: number }
interface Cart { items: Item[] }
export function control(): PositiveOrZeroNumber { return -1; }
const shared: Item = { price: 5 };
const cart: Cart = { items: [{ price: 5 }] };
function add(to: Cart, item: Item): void { to.items[0] = item; }
function change(): void { const list: Loose[] = []; const run = (): void => { for (const item of list) { item.price = -1; } }; list.push(shared); run(); } export function use(): PositiveOrZeroNumber { change(); return shared.price; }
