class Three implements Iterable<number> {
  [Symbol.iterator](): Iterator<number> {
    let left = 3;
    return {
      next(): IteratorResult<number> {
        left -= 1;
        return left < 0 ? { done: true, value: undefined } : { done: false, value: left };
      },
    };
  }
}
function all(): number {
  let sum = 0;
  for (const value of new Three()) {
    sum += value;
  }
  return sum;
}
console.log(all());

export {};
