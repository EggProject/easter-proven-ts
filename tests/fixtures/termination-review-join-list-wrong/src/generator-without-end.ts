// The step of a generator is replaced by one that never says that it is done.
interface Item { price: number }
function* one(): Generator<number, undefined> { yield 1; }
function make(): Item & Iterable<number> { const made: Item & Iterable<number> = Object.assign(one(), { price: 5, next(): IteratorResult<number, undefined> { return { done: false, value: 1 }; } }); return made; }
function run(items: readonly number[]): void { for (const one of items) { void one; } }
export function use(): number { const both = make(); const hidden: any = both; run(hidden); return 1; }
