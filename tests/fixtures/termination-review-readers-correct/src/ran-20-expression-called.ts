function all(): number {
  let sum = 0;
  for (const value of (function* (): Generator<number> {
    yield 1;
    yield 2;
  })()) {
    sum += value;
  }
  return sum;
}
console.log(all());

export {};
