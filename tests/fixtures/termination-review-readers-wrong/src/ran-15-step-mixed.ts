function* range(start: number, end: number, step: number): Generator<number> {
  for (let index = start; index < end; index += step) {
    yield index;
  }
}
function some(): number {
  return [...range(0, 10, 2)].length;
}
function all(): number {
  let sum = 0;
  for (const value of range(0, 10, -1)) {
    sum += value;
  }
  return sum;
}
console.log(some());
all();

export {};
