function probe(): number {
  const first: Iterable<number> = [1, 2];
  let sum = 0;
  for (const step of first) {
    sum += step;
  }
  return sum;
}
console.log(probe());

export {};
