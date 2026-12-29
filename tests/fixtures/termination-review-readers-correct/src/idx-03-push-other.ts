function* read(list: number[]): Generator<number> {
  for (let index = 0; index < list.length; index++) {
    yield list[index] ?? 0;
  }
}
function all(): number {
  const list = [1, 2];
  const other: number[] = [];
  for (const value of read(list)) {
    other.push(value);
  }
  return other.length;
}
console.log(all());

export {};
