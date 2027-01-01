function* evens(): Generator<number> {
  let next = 0;
  while (true) {
    yield next;
    next += 2;
  }
}
function all(): number {
  for (const value of evens()) {
    if (value === 3) {
      return value;
    }
  }
  return 0;
}
all();

export {};
