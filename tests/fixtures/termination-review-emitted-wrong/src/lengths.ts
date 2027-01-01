import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
interface Item { a: number }
interface Holder { list: readonly Item[] | string }
class Own implements ReadonlyArray<Item> { [n: number]: Item; public length: number = -1; }
interface Own extends ReadonlyArray<Item> {}
class Sub extends Own {}
function made(): readonly Item[] | string { return new Own(); }
export function asserted(): PositiveOrZeroNumber { const list: readonly Item[] | string = new Own() as readonly Item[] | string; return list.length; }
export function direct(): PositiveOrZeroNumber { return (new Own() as readonly Item[] | string).length; }
export function plain(): PositiveOrZeroNumber { const list: readonly Item[] | string = new Own(); return list.length; }
export function given(): PositiveOrZeroNumber { return made().length; }
export function field(): PositiveOrZeroNumber { const box: Holder = { list: new Sub() }; return box.list.length; }
export function changed(): PositiveOrZeroNumber { let list: readonly Item[] | string = []; list = new Own(); return list.length; }
export function literal(): PositiveOrZeroNumber { const list: readonly Item[] | string = { length: -1 } as unknown as readonly Item[] | string; return list.length; }
export function noUnion(): PositiveOrZeroNumber { const list: readonly Item[] = new Own() as readonly Item[]; return list.length; }
export function parsed(text: string): PositiveOrZeroNumber { const list: readonly Item[] | string = JSON.parse(text) as readonly Item[] | string; return list.length; }
export function parsedPlain(text: string): PositiveOrZeroNumber { const list: readonly Item[] = JSON.parse(text) as readonly Item[]; return list.length; }
