class Steps {
  public [Symbol.iterator](): Iterator<number> {
    return {
      next(): IteratorResult<number> { return { done: false, value: 1 }; },
      throw(): IteratorResult<number> { run(); return { done: true, value: 1 }; },
    };
  }
}
function* walk(): Generator<number> { yield* new Steps() as Iterable<number>; }
export function run(): void { const steps: Generator<number> = walk(); steps.next(); steps.throw(new Error("a")); }
