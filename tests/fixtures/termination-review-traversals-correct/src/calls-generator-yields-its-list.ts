function* read(list: number[]): Generator<number[], void> {
  for (const _one of list) {
    yield list;
  }
}
export function run(): number {
  let sum = 0;
  for (const got of read([1])) {
    sum += got.length;
  }
  return sum;
}
