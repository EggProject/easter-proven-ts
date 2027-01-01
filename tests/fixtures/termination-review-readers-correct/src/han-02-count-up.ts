const source: Iterable<number> = {
  [Symbol.iterator](): Iterator<number> {
    let index = 0;
    return {
      next(): IteratorResult<number> {
        if (index >= 4) {
          return { done: true, value: undefined };
        }
        const value = index;
        index += 1;
        return { done: false, value };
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
