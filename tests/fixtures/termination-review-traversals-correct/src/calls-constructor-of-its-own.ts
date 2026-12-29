class Own {
  public *[Symbol.iterator](): Generator<number, void> {
    yield 1;
  }
}
export const run = (): number[] => [...new Own()];
