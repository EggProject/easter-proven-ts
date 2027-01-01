function* swing(): Generator<number> {
  let next = 0;
  while (true) {
    yield next;
    next += 1;
    if (next > 5) {
      next = 0;
    }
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
