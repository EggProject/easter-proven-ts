function* read(this: void, first: number[], second: number[]): Generator<number, void> {
  yield* first;
  console.log(second.length);
}
export function run(): number {
  const grown: number[] = [1];
  const other: number[] = [];
  for (const x of read(grown, [])) {
    other.push(x);
  }
  return other.length;
}
