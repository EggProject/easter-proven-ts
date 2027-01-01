function* swing(): Generator<number> {
  let next = 0;
  while (true) {
    next -= 1;
    yield next;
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
