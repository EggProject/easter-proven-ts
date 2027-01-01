function* read(list: number[]): Generator<number> {
  let index = 0;
  for (;;) {
    if (index >= list.length) {
      return;
    }
    yield list[index] ?? 0;
    index++;
  }
}
function all(list: number[]): number[] {
  return [...read(list)];
}
console.log(all([1, 2]).length);

export {};
