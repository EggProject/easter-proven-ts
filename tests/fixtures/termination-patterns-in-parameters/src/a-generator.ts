// A pattern of a list runs a generator that adds to the list.
const list: number[] = [1];
function* give(): Generator<number, void, unknown> {
  list.push(1);
  yield 1;
}
function read([count]: Iterable<number>): number {
  return count ?? 0;
}
export function f(): number {
  let sum = 0;
  for (const value of list) {
    sum = sum + value * read(give());
  }
  return sum;
}
