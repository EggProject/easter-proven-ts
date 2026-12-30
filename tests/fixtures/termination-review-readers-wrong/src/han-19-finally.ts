const source: Iterable<number> = {
  [Symbol.iterator](): Iterator<number> {
    let left = 3;
    return {
      next(): IteratorResult<number> {
        try {
          left -= 1;
          return left < 0 ? { done: true, value: undefined } : { done: false, value: left };
        } finally {
          left = 3;
        }
      },
    };
  },
};
function all(): number {
  let sum = 0;
  for (const value of source) {
    sum += value;
  }
  return sum;
}
all();

export {};
