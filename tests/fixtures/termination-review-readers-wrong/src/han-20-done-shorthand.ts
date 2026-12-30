const source: Iterable<number> = {
  [Symbol.iterator](): Iterator<number> {
    let left = 3;
    return {
      next(): IteratorResult<number> {
        left -= 1;
        const done = false;
        return { done, value: left };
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
