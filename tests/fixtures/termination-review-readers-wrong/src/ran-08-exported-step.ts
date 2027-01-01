export function* evens(count: number): Generator<number> {
  for (let index = 0; index < count; index++) {
    if (index < 0) {
      yield index;
    }
  }
}
export function all(): number {
  let sum = 0;
  for (const value of evens(5)) {
    sum += value;
  }
  return sum;
}
evens(Infinity).next();
