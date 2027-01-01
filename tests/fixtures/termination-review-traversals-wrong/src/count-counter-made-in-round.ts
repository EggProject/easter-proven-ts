function* ones(): Generator<number, void> {
  for (;;) {
    yield 1;
  }
}
export function run(): number {
  let sum = 0;
  for (const value of ones()) {
    let count = 0;
    count += value;
    if (count >= 5) {
      break;
    }
    sum = count;
  }
  return sum;
}
