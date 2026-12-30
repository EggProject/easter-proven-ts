function* halves(): Generator<number> {
  let next = 0;
  while (true) {
    yield next;
    next = (next + 10) / 2;
  }
}
function all(): number {
  for (const value of halves()) {
    if (value > 10) {
      return value;
    }
  }
  return 0;
}
all();

export {};
