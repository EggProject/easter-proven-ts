function* ones(): Generator<number, void> {
  for (;;) {
    yield 1;
  }
}
export function run(): number {
  let count = 0;
  let limit = 5;
  for (const value of ones()) {
    count += value;
    count += 1;
    limit += 3;
    if (count >= limit) {
      break;
    }
  }
  return count;
}
