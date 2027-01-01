function* read(list: number[]): Generator<number> {
  let index = 0;
  for (;;) {
    if (index >= list.length) {
      return;
    }
    yield list[index] ?? 0;
  }
}
function all(list: number[]): number[] {
  return [...read(list)];
}
all([1, 2]);

export {};
