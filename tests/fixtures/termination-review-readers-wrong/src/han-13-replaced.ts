const source: { [Symbol.iterator](): Iterator<number> } = {
  [Symbol.iterator](): Iterator<number> {
    let left = 3;
    return {
      next(): IteratorResult<number> {
        left -= 1;
        return left < 0 ? { done: true, value: undefined } : { done: false, value: left };
      },
    };
  },
};
source[Symbol.iterator] = (): Iterator<number> => ({
  next(): IteratorResult<number> {
    return { done: false, value: 1 };
  },
});
function all(): number {
  let sum = 0;
  for (const value of source) {
    sum += value;
  }
  return sum;
}
all();

export {};
