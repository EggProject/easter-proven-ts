// The class has a step that ends, and one of its objects gets another one.
class Steps extends Iterator<number, undefined> { price = 5; next(): IteratorResult<number, undefined> { return { done: true, value: undefined }; } }
const shared = new Steps();
shared.next = (): IteratorResult<number, undefined> => ({ done: false, value: 1 });
function run(items: readonly number[]): void { for (const one of items) { void one; } }
export function other(): number { const hidden: any = shared; run(hidden); return 1; }
