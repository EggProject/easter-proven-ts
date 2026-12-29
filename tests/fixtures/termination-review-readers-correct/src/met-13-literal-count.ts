const tools = {
  *upTo(count: number): Generator<number> {
    for (let index = 0; index < count; index++) {
      yield index;
    }
  },
};
function all(): number {
  let sum = 0;
  for (const value of tools.upTo(4)) {
    sum += value;
  }
  return sum;
}
console.log(all());

export {};
