function range(from: number, to: number): Iterable<number> {
  return {
    [Symbol.iterator](): Iterator<number> {
      let current = from;
      to = Infinity;
      return {
        next(): IteratorResult<number> {
          if (current > to) {
            return { done: true, value: undefined };
          }
          return { done: false, value: current++ };
        },
      };
    },
  };
}
function all(): number {
  let sum = 0;
  for (const value of range(1, 5)) {
    sum += value;
  }
  return sum;
}
all();

export {};
