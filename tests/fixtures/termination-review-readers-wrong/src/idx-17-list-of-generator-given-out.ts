function* read(): Generator<number[]> {
  const list = [1, 2];
  for (let index = 0; index < list.length; index++) {
    yield list;
  }
}
function all(): void {
  for (const value of read()) {
    value.push(1);
  }
}
all();

export {};
