function* ones(): Generator<number, void> {
  for (;;) {
    yield 1;
  }
}
const limit = 1 / 0;
export function run(): number[] {
  return ones().take(limit).toArray();
}
