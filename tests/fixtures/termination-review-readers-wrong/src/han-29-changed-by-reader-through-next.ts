function count(): Iterator<number> & Iterable<number> {
  let current = 0;
  let step = 1;
  return {
    next(): IteratorResult<number> {
      current += step;
      step = 0;
      return current > 3 ? { done: true, value: undefined } : { done: false, value: current };
    },
    [Symbol.iterator](): Iterator<number> {
      return this;
    },
  };
}
function all(): number {
  let sum = 0;
  for (const value of count()) {
    sum += value;
  }
  return sum;
}
all();

export {};
