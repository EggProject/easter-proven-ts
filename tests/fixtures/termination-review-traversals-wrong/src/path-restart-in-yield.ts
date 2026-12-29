export function* walk(): Generator<number, void> {
  yield [...walk()].length;
}
