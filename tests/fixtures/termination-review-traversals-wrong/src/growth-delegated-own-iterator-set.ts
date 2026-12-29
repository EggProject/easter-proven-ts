const list = new Set<number>([1]);
class Adder {
  public *[Symbol.iterator](): Generator<number, void> {
    list.add(list.size + 1);
  }
}
function* grow(): Generator<number, void> {
  for (const value of list) {
    yield* new Adder();
  }
}
export function run(): number {
  let last = 0;
  for (const value of grow()) {
    last = value;
  }
  return last;
}
