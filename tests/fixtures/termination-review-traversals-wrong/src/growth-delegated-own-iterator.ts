class Adder {
  public constructor(private readonly list: number[]) {}
  public *[Symbol.iterator](): Generator<number, void> {
    this.list.push(1);
  }
}
function* grow(values: number[]): Generator<number, void> {
  for (const value of values) {
    yield* new Adder(values);
  }
}
export function run(start: number[]): number {
  let last = 0;
  for (const value of grow(start)) {
    last = value;
  }
  return last;
}
