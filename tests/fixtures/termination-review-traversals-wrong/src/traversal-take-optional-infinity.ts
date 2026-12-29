function* ones(): Generator<number, void> {
  for (;;) {
    yield 1;
  }
}
export function run(): number {
  let last = 0;
  for (const value of ones().take(Number.POSITIVE_INFINITY)) {
    last = value;
  }
  return last;
}
