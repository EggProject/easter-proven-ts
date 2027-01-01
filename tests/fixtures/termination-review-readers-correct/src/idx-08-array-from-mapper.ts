function* read(list: number[]): Generator<number> {
  for (let index = 0; index < list.length; index++) {
    yield list[index] ?? 0;
  }
}
function all(list: number[]): number {
  return Array.from(read(list), (value: number): number => value + 1).length;
}
console.log(all([1, 2]));

export {};
