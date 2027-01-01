function* ones(): Generator<number, void> {
  for (;;) {
    yield 1;
  }
}
export function run(count: number): number[] {
  return ones().take(count).toArray();
}
