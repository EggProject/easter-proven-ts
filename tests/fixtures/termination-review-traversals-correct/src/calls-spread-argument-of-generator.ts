function* read(first: number[], second: number[], third: number[]): Generator<number, void> {
  yield* second;
  console.log(first.length, third.length);
}
export function run(): number {
  const pair: [number[], number[]] = [[], [1]];
  const other: number[] = [];
  for (const x of read(...pair, [])) {
    other.push(x);
  }
  return other.length;
}
