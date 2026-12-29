function* ones(): Generator<number, void> {
  for (;;) {
    yield 1;
  }
}
export function run(): number {
  let count = 0;
  let limit = 5;
  const raise = (): void => {
    limit += 2;
  };
  for (const value of ones()) {
    count += 1;
    raise();
    if (count >= limit) {
      break;
    }
    void value;
  }
  return count;
}
