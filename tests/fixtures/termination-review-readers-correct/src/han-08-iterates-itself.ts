function count(to: number): IterableIterator<number> {
  let current = 0;
  return {
    next(): IteratorResult<number> {
      current += 1;
      return current > to ? { done: true, value: undefined } : { done: false, value: current };
    },
    [Symbol.iterator](): IterableIterator<number> {
      return this;
    },
  };
}
function all(): number {
  let sum = 0;
  for (const value of count(5)) {
    sum += value;
  }
  return sum;
}
console.log(all());

export {};
