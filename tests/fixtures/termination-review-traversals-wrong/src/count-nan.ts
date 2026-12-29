function* ones(): Generator<number, void> {
  for (;;) {
    yield 1;
  }
}
export function run(start: number): number {
  let count = start;
  for (const value of ones()) {
    count += 1;
    if (count >= 5) {
      break;
    }
    void value;
  }
  return count;
}
