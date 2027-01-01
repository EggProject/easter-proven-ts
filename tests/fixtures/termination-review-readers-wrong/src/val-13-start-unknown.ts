function* from(start: number): Generator<number> {
  let next = start;
  while (true) {
    yield next;
    next++;
  }
}
function all(start: number): number {
  for (const value of from(start)) {
    if (value > 9) {
      return value;
    }
  }
  return 0;
}
all(-Infinity);

export {};
