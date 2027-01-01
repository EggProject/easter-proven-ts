function* ones(): Generator<number, void> {
  for (;;) {
    yield 1;
  }
}
export const taken = (): number[] => ones().take(1e999).toArray();
