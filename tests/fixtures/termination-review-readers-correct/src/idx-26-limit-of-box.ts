function* count(limit: number): Generator<number> {
  for (let index = 0; index < limit; index++) {
    yield index;
  }
}
function all(): number {
  let sum = 0;
  for (const value of count(3)) {
    sum += value;
  }
  return sum;
}
console.log(all());

export {};
