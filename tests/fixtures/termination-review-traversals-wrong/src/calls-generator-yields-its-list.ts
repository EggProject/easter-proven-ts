function* read(list: number[]): Generator<number[], void> {
  for (const _one of list) {
    yield list;
  }
}
export function run(): void {
  for (const got of read([1])) {
    got.push(1);
  }
}
