function* range(start: number, end: number): Generator<number> {
  for (let index = start; index < end; index++) {
    yield index;
  }
}
function all(): number {
  let sum = 0;
  for (const value of range(2, 6)) {
    sum += value;
  }
  return sum;
}
console.log(all());

export {};
