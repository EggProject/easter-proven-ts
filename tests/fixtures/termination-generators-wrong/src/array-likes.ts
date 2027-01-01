// The wrong twins of Array.from with an ArrayLike: the program itself gives the value elements without an end.
export function growsInTheFunction(values: number[]): number[] {
  const same: ArrayLike<number> = values;
  return Array.from(same, (value: number): number => {
    values.push(value);
    return value;
  });
}

export function growsBehindTheType(same: ArrayLike<number>): number[] {
  return Array.from(same, (value: number): number => {
    (same as number[]).push(value);
    return value;
  });
}

export function hasAnEndlessIterator(): number[] {
  const endless: ArrayLike<number> & Iterable<number> = {
    length: 1,
    0: 1,
    *[Symbol.iterator](): Generator<number> {
      for (;;) {
        yield 1;
      }
    },
  };
  return Array.from(endless);
}
