function* read(this: void, first: number[], second: number[]): Generator<number, void> {
  yield* first;
  console.log.name;
}
export function run(): void {
  const grown: number[] = [1];
  for (const x of read(grown, [])) {
    grown.push(x);
  }
}
