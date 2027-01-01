function* ones(): Generator<number, void> {
  for (;;) {
    yield 1;
  }
}
export const dropped = (): IteratorResult<number> => ones().drop(1e999).next();
