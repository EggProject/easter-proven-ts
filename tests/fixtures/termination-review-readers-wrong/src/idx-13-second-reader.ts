function* read(list: number[]): Generator<number> {
  for (let index = 0; index < list.length; index++) {
    yield list[index] ?? 0;
  }
}
function first(list: number[]): number {
  return [...read(list)].length;
}
function all(list: number[]): void {
  for (const value of read(list)) {
    list.push(value);
  }
}
console.log(first([1]));
all([1, 2]);

export {};
