function* digits(): Generator<number> {
  let digit = 0;
  for (;;) {
    yield digit;
    digit = (digit + 1) % 10;
  }
}
function all(): number {
  for (const value of digits()) {
    if (value === 10) {
      return value;
    }
  }
  return 0;
}
all();

export {};
