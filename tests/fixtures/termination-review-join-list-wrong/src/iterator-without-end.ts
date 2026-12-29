// The object behind the list is an iterator whose next never says that it is done.
interface Item { price: number }
function make(): Item & Iterable<number> { return Object.assign(Object.create(Iterator.prototype), { price: 5, next(): IteratorResult<number, undefined> { return { done: false, value: 1 }; } }); }
function run(items: readonly number[]): void { for (const one of items) { void one; } }
export function use(): number { const both = make(); const hidden: any = both; run(hidden); return 1; }
