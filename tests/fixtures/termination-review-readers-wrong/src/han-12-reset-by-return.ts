const source: Iterable<number> = {
  [Symbol.iterator](): Iterator<number> {
    let left = 3;
    return {
      next(): IteratorResult<number> {
        left -= 1;
        if (left < 0) {
          left = 3;
        }
        return { done: left < 0, value: left };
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
