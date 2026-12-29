function* ones(): Generator<number, void> {
  for (;;) {
    yield 1;
  }
}
export const dropped = (): IteratorResult<number> => ones().drop(3).next();
export const taken = (): number[] => ones().take(3).toArray();
