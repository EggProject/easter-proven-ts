function count(): IterableIterator<number> & { again(): void } {
  let current = 0;
  return {
    again(): void {
      current = 0;
    },
    next(): IteratorResult<number> {
      current += 1;
      return current > 3 ? { done: true, value: undefined } : { done: false, value: current };
    },
    [Symbol.iterator](): IterableIterator<number> {
      return this;
    },
  };
}
function all(): number {
  const numbers = count();
  let sum = 0;
  for (const value of numbers) {
    sum += value;
    numbers.again();
  }
  return sum;
}
all();

export {};
