function* digits(): Generator<number, void> {
  let digit = 0;
  for (;;) {
    yield digit;
    digit = (digit + 1) % 10;
  }
}
const limit = Number("11");
export function program(): number {
  for (const value of digits()) {
    if (value === limit) {
      return value;
    }
  }
  return 0;
}
