class Source implements Iterator<number> { [Symbol.iterator](): Source { return new Source(); } next(): IteratorResult<number> { return { done: false, value: 1 }; } throw(): IteratorResult<number> { f(); return { done: true, value: 1 }; } }
function* g(): Generator<number> { yield* new Source(); }
export function f(): void { const x = g(); x.next(); x.throw(new RangeError("a")); }
