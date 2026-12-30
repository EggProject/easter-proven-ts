const source: Iterable<number> = {
  [Symbol.iterator](): Iterator<number> {
    return {
      next(): IteratorResult<number> {
        return { done: false, value: 1 };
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
console.log(all());

export {};
