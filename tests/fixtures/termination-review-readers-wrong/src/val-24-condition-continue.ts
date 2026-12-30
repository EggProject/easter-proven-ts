function* naturals(): Generator<number> {
  let next = 0;
  while (true) {
    yield next;
    next += 1;
  }
}
function all(): number {
  for (const value of naturals()) {
    if (value > 5) {
      continue;
    }
    if (value > 9) {
      return value;
    }
  }
  return 0;
}
all();

export {};
