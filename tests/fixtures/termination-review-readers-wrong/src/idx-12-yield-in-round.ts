function* read(list: number[]): Generator<number> {
  for (let index = 0; index < list.length; index++) {
    yield list[index] ?? 0;
  }
}
function* twice(list: number[]): Generator<number> {
  for (const value of read(list)) {
    yield value * 2;
  }
}
function all(list: number[]): void {
  for (const value of twice(list)) {
    list.push(value);
  }
}
all([1, 2]);

export {};
