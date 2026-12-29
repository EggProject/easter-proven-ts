function* range(count: number): Generator<number> {
  for (let index = 0; index < count; index++) {
    yield index;
  }
}
function all(list: readonly number[]): number {
  let sum = 0;
  for (const index of range(list.length)) {
    sum += index;
  }
  return sum;
}
console.log(all([1, 2]));

export {};
