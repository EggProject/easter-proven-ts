function* count(box: { limit: number }): Generator<number> {
  for (let index = 0; index < box.limit; index++) {
    yield index;
  }
}
function all(): void {
  const box = { limit: 3 };
  for (const value of count(box)) {
    box.limit = value + 2;
  }
}
all();

export {};
