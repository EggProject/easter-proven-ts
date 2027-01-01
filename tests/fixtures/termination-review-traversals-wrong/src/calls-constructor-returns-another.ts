class Own {
  public constructor(given?: Own) {
    if (given !== undefined) {
      return given;
    }
  }
  public *[Symbol.iterator](): Generator<number, void> {
    yield 1;
  }
}
class Endless extends Own {
  public override *[Symbol.iterator](): Generator<number, void> {
    for (;;) {
      yield 1;
    }
  }
}
export const run = (): number[] => [...new Own(new Endless())];
