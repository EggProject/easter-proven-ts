function* ones(): Generator<number, void> {
  for (;;) {
    yield 1;
  }
}
export function run(): number {
  let count = 0;
  const reset = (): void => {
    count = 0;
  };
  for (const value of ones()) {
    count += 1;
    reset();
    if (count >= 5) {
      break;
    }
    void value;
  }
  return count;
}
