const list: number[] = [1];
class Pair {
  public *[Symbol.iterator](): Generator<number, void> {
    yield 1;
    yield 2;
  }
}
function* read(): Generator<number, void> {
  for (const value of list) {
    yield value;
    yield* new Pair();
  }
}
export function run(): number {
  let last = 0;
  for (const value of read()) {
    last = value;
  }
  return last;
}
