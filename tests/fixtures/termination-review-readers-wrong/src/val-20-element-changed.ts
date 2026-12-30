function* naturals(): Generator<number> {
  let next = 0;
  while (true) {
    yield next;
    next += 1;
  }
}
function all(): number {
  for (let value of naturals()) {
    value = 0;
    if (value > 9) {
      return value;
    }
  }
  return 0;
}
all();

export {};
