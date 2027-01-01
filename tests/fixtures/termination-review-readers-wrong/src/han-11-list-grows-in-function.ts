const numbers = [1, 2, 3];
const source: Iterable<number> = {
  [Symbol.iterator](): Iterator<number> {
    let index = 0;
    return {
      next(): IteratorResult<number> {
        if (index >= numbers.length) {
          return { done: true, value: undefined };
        }
        index += 1;
        return { done: false, value: index };
      },
    };
  },
};
function keep(value: number): void {
  numbers.push(value);
}
function all(): void {
  for (const value of source) {
    keep(value);
  }
}
all();

export {};
