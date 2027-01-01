function count(): IterableIterator<number> {
  let current = 5;
  return {
    next(): IteratorResult<number> {
      current += 1;
      return current === 7 ? { done: true, value: undefined } : { done: false, value: current };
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
  }
  for (const value of numbers) {
    sum += value;
  }
  return sum;
}
all();

export {};
