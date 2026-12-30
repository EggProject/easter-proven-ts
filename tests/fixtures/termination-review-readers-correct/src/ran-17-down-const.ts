function* down(count: number): Generator<number> {
  for (let index = count; index > 0; index--) {
    yield index;
  }
}
function all(): number {
  let sum = 0;
  for (const value of down(5)) {
    sum += value;
  }
  return sum;
}
console.log(all());

export {};
