function all(): number {
  let sum = 0;
  for (const value of (function* (): Generator<number> {
    while (true) {
      yield 1;
    }
  })()) {
    sum += value;
  }
  return sum;
}
all();

export {};
