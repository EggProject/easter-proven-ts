function* range(count: number = 5): Generator<number> {
  for (let index = 0; index < count; index++) {
    yield index;
  }
}
function all(): number {
  let sum = 0;
  for (const value of range(3)) {
    sum += value;
  }
  return sum;
}
console.log(all());

export {};
