const list: number[] = [1];
class Two {
  public *[Symbol.iterator](): Generator<number, void> {
    yield 1;
    yield 2;
  }
}
function* all(): Generator<number, void> {
  for (const value of list) {
    yield* new Two();
  }
}
export function run(): number {
  let last = 0;
  for (const value of all()) {
    last = value;
  }
  return last;
}
