const tools = {
  *upTo(count: number): Generator<number> {
    for (let index = 0; index < count; index++) {
      yield index;
    }
  },
};
const { upTo } = tools;
function few(): number {
  return [...tools.upTo(4)].length;
}
function all(): number {
  let sum = 0;
  for (const value of upTo(Infinity)) {
    sum += value;
  }
  return sum;
}
console.log(few());
all();

export {};
