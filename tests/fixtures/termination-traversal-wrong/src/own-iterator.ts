const endless: Iterable<number> = {
  [Symbol.iterator](): Iterator<number> {
    return {
      next(): IteratorResult<number> {
        return { done: false, value: 1 };
      },
    };
  },
};

export function ownIterator(): number[] {
  return Array.from(endless);
}

export function ownIteratorInLoop(): void {
  for (const value of endless) {
    console.log(value);
  }
}
