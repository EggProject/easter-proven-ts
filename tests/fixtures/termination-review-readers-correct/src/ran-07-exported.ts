export function* range(count: number): Generator<number> {
  for (let index = 0; index < count; index++) {
    yield index;
  }
}
export function all(): number {
  let sum = 0;
  for (const value of range(5)) {
    sum += value;
  }
  return sum;
}
console.log(all());
