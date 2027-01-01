function* range(count: number): Generator<number> {
  for (let index = 0; index < count; index++) {
    yield index;
  }
}
function few(): number {
  return [...range(3)].length;
}
function all(): number {
  let sum = 0;
  for (const value of range(Infinity)) {
    sum += value;
  }
  return sum;
}
console.log(few());
all();

export {};
