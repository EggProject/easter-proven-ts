function count(): Iterable<number> {
  let current = 0;
  return {
    [Symbol.iterator](): Iterator<number> {
      current = 0;
      return {
        next(): IteratorResult<number> {
          current += 1;
          return current > 3 ? { done: true, value: undefined } : { done: false, value: current };
        },
      };
    },
  };
}
function all(): number {
  const numbers = count();
  let sum = 0;
  for (const value of numbers) {
    for (const other of numbers) {
      sum += value + other;
      break;
    }
  }
  return sum;
}
all();

export {};
