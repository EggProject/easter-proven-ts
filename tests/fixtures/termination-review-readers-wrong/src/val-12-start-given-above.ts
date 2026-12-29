function* from(start: number): Generator<number> {
  let next = start;
  while (true) {
    yield next;
    next++;
  }
}
function all(): number {
  for (const value of from(5)) {
    if (value === 4) {
      return value;
    }
  }
  return 0;
}
all();

export {};
