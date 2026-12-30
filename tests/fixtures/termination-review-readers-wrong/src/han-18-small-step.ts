const source: Iterable<number> = {
  [Symbol.iterator](): Iterator<number> {
    let left = 9007199254740994;
    return {
      next(): IteratorResult<number> {
        left -= 0.5;
        return left < 0 ? { done: true, value: undefined } : { done: false, value: left };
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
