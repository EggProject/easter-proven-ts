// The step says done only in one of its results.
interface Item { price: number }
let calls = 0;
function make(): Item & Iterable<number> { return Object.assign(Object.create(Iterator.prototype), { price: 5, next(): IteratorResult<number, undefined> { calls = calls + 1; if (calls < 0) { return { done: true, value: undefined }; } return { done: false, value: 1 }; } }); }
class Steps extends Iterator<number, undefined> { price = 5; next(): IteratorResult<number, undefined> { return { done: true, value: undefined }; } }
const shared = new Steps();
shared.next = (): IteratorResult<number, undefined> => ({ done: false, value: 1 });
function run(items: readonly number[]): void { for (const one of items) { void one; } }
export function use(): number { const both = make(); const hidden: any = both; run(hidden); return 1; }
export function other(): number { const hidden: any = shared; run(hidden); return 1; }
