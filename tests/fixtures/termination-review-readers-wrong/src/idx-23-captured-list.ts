function all(): void {
  const list = [1, 2];
  function* read(): Generator<number> {
    for (let index = 0; index < list.length; index++) {
      yield list[index] ?? 0;
    }
  }
  for (const value of read()) {
    list.push(value);
  }
}
all();

export {};
