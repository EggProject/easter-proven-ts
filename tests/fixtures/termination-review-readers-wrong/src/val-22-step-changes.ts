let step = 1;
function* from(): Generator<number> {
  let next = 0;
  while (true) {
    yield next;
    next += step;
  }
}
function all(): number {
  for (const value of from()) {
    if (value > 9) {
      return value;
    }
    step = 0;
  }
  return 0;
}
all();

export {};
