function add(target: Iterable<number>): void {
  if (Array.isArray(target)) {
    target.push(1);
  }
}
function probe(): number {
  const first: Iterable<number> = [1, 2];
  let sum = 0;
  for (const step of first) {
    sum += step;
    add(first);
  }
  return sum;
}
probe();

export {};
