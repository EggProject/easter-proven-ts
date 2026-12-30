let place = 0;
function* read(list: number[]): Generator<number> {
  for (place = 0; place < list.length; place++) {
    yield list[place] ?? 0;
  }
}
function all(list: number[]): number {
  let sum = 0;
  for (const value of read(list)) {
    sum += value;
    place--;
  }
  return sum;
}
all([1, 2]);

export {};
