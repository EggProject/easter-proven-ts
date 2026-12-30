function f(values: { [key: number]: number; [Symbol.iterator](): Iterator<number> }): void {
  for (const value of values) {
    values[4] = value;
  }
}
f({
  *[Symbol.iterator](): Generator<number> {
    while (true) {
      yield 1;
    }
  },
});

export {};
