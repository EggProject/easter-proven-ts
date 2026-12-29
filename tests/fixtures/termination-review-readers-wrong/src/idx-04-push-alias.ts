function* read(list: number[]): Generator<number> {
  for (let index = 0; index < list.length; index++) {
    yield list[index] ?? 0;
  }
}
function all(list: number[], other: number[]): void {
  for (const value of read(list)) {
    other.push(value);
  }
}
const both = [1, 2];
all(both, both);

export {};
