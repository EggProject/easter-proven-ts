function* read(first: number[], second: number[], third: number[]): Generator<number, void> {
  yield* second;
  console.log(first.length, third.length);
}
export function run(): void {
  const pair: [number[], number[]] = [[], [1]];
  for (const x of read(...pair, [])) {
    pair[1].push(x);
  }
}
