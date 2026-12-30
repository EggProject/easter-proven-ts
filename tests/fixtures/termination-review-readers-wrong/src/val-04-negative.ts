function* naturals(): Generator<number> {
  let next = 0;
  while (true) {
    yield next;
    next += 1;
  }
}
function all(): number {
  let sum = 0;
  for (const value of naturals()) {
    if (value === -1) {
      break;
    }
    sum += value;
  }
  return sum;
}
all();

export {};
