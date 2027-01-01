function* swing(): Generator<number> {
  let next = 0;
  while (true) {
    yield next;
    yield 0;
    next = 0;
    next += 1;
  }
}
function all(): number {
  for (const value of swing()) {
    if (value > 9) {
      return value;
    }
  }
  return 0;
}
all();

export {};
