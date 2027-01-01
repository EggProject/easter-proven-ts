const limit = 4;
const source: Iterable<number> = {
  [Symbol.iterator](): Iterator<number> {
    let left = 0;
    return {
      next(): IteratorResult<number> {
        left += 1;
        return left > limit
          ? { done: true, value: undefined }
          : { done: false, value: left * limit };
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
