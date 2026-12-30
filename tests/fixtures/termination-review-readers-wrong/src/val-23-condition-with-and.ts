function* naturals(): Generator<number> {
  let next = 0;
  while (true) {
    yield next;
    next += 1;
  }
}
function all(never: boolean): number {
  for (const value of naturals()) {
    if (value > 9 && never) {
      return value;
    }
  }
  return 0;
}
all(false);

export {};
