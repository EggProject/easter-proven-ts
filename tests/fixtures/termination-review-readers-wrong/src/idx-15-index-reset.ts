function* read(list: number[]): Generator<number> {
  for (let index = 0; index < list.length; index++) {
    yield list[index] ?? 0;
    index--;
  }
}
function all(list: number[]): number {
  let sum = 0;
  for (const value of read(list)) {
    sum += value;
  }
  return sum;
}
all([1, 2]);

export {};
