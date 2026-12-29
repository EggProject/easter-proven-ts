function over(list: readonly number[]): Iterable<number> {
  return {
    [Symbol.iterator](): Iterator<number> {
      let index = 0;
      return {
        next(): IteratorResult<number> {
          if (index >= list.length) {
            return { done: true, value: undefined };
          }
          const value = list[index] ?? 0;
          index += 1;
          return { done: false, value };
        },
      };
    },
  };
}
function all(): number {
  const numbers = [1, 2, 3];
  let sum = 0;
  for (const value of over(numbers)) {
    sum += value;
    numbers.push(value);
  }
  return sum;
}
all();

export {};
